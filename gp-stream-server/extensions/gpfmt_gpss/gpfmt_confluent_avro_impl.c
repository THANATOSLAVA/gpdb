#include "gpfmt_gpss.h"

#include "libserdes/serdes.h"
#include "libserdes/serdes-avro.h"

#include "gpfmt_confluent_avro.h"
#include "base64.h"

#include "gpfmt_multi_container.h"

#include <openssl/evp.h>
#include <openssl/aes.h>
#include "storage/fd.h"

Datum confluent_avro_import(PG_FUNCTION_ARGS);

typedef struct {
    uint16_t magic;
    uint16_t flag;
    uint32_t length;
} confluent_avro_message_header;

/*
 * libserdes uses malloc and we don't have a good place to free them since in most cases
 * the same schema_registry_url will be used again in the same session. By keeping the
 * serdes handle, the schema can be found in cache without sending a http request to
 * registry server.
 * serdes_registry_url is used to mark the current handle. As long as the schema url
 * stays the same, no need to create a new handle.
 * Those two get destroyed along with the process.
 */
static char* serdes_registry_url = NULL;
static serdes_t *serdes_handle = NULL;

static void
init_serdes(const char *schema_registry_url, const format_confluent_avro_params *params);
static void
parse_params(formatter_context *context, format_confluent_avro_params *params);

#define MAXBLOCKSIZE_PKCS7 128
#define MAX_URL_SIZE 2048
#define AES_BLOCK_SIZE 16
#define MAX_SALT_KEY_SIZE 1024

int pkcs7_unpad(char *buff, size_t blocksize, size_t buff_size) {
    if (buff_size < blocksize || (buff == NULL) || (blocksize > MAXBLOCKSIZE_PKCS7)) {
        elog(WARNING, "invalid unpad arg!\n");
        return -1;
    }

    char pad = buff[buff_size-1];
    for (int i = 0; i < pad && i < buff_size; i++) 
        buff[buff_size - 1 -i] = 0x0;

    return pad;
}

int aes_init(unsigned char *key_data, int key_data_len, unsigned char *salt, EVP_CIPHER_CTX *d_ctx)
{
    int i, nrounds = 15432;
    unsigned char key[32];
    i = PKCS5_PBKDF2_HMAC(key_data, key_data_len, salt, strlen(salt), nrounds, EVP_sha256(), sizeof(key), key);
    if (i != 1) {
        elog(ERROR, "PKCS5_PBKDF2_HMAC failed, ret  = %d\n", i);
        return -1;
    }

    unsigned char iv[AES_BLOCK_SIZE] = {'g', 'p', 's', 'c', 'h', 'e', 'm', 'a', 'r', 'e', 'g', 'i', 's', 't', 'r', 'y'};
    EVP_CIPHER_CTX_init(d_ctx);
    EVP_DecryptInit_ex(d_ctx, EVP_aes_256_cbc(), NULL, key, iv);
    return 0;
}

/*
 * Decrypt *len bytes of ciphertext
 */
unsigned char *aes_decrypt(EVP_CIPHER_CTX *e, unsigned char *ciphertext, int *len)
{
    int p_len = *len, f_len = 0;
    unsigned char *plaintext = malloc(p_len);

    EVP_DecryptInit_ex(e, NULL, NULL, NULL, NULL);
    EVP_DecryptUpdate(e, plaintext, &p_len, ciphertext, *len);
    EVP_DecryptFinal_ex(e, plaintext+p_len, &f_len);

    pkcs7_unpad(plaintext, AES_BLOCK_SIZE, *len);
    *len = p_len + f_len;
    return plaintext;
}

char* unshadow(char* ciphertext_base64)
{
    EVP_CIPHER_CTX* de = EVP_CIPHER_CTX_new();

    unsigned char salt[] = {'g', 'p', 's', 'c', 'h', 'e', 'm', 'a', 'r', 'e', 'g', 'i', 's', 't', 'r', 'y', 0};
    unsigned char key_data[MAX_SALT_KEY_SIZE] = {0};
    int key_data_len, i;

    char *home_dir = getenv("HOME");
    if (home_dir == NULL) {
       elog(WARNING, "Can not read the env value HOME");
    }
    char file_path[256];
    snprintf(file_path, sizeof(file_path), "%s/.gpss_schema_registry_passwd", home_dir);
    
    FILE *fp = AllocateFile(file_path, "r");
    if (fp == NULL) {
        elog(INFO, "Using the default AES password for avro schema registry");
        snprintf(key_data, MAX_SALT_KEY_SIZE, "gpsskafkaschemaregistry");
    } else {
        elog(INFO, "Load the AES password from ~/.gpss_schema_registry_passwd for avro schema registry.");
        fgets(key_data, MAX_SALT_KEY_SIZE, fp);
        FreeFile(fp);
    }

    key_data_len = strlen(key_data);

    if (aes_init(key_data, key_data_len, salt, de)) 
    {
        elog(ERROR, "Couldn't initialize AES cipher\n");
    }

    char *ciphertext = (char *) palloc(pg_b64_dec_len(strlen(ciphertext_base64)) + 1);
    int len = pg_b64_decode(ciphertext_base64, strlen(ciphertext_base64), ciphertext);
    if (len <= 0) 
    {
        elog(ERROR, "pg_b64_decode failed\n");
    }

    char* plaintext = (char *) aes_decrypt(de, ciphertext, &len);

    EVP_CIPHER_CTX_free(de);
    pfree(ciphertext);
    return plaintext; 
}

/* return the index of fisrt word SHADOW_, return -1 if none */
int find_first_shadow(char *str) {
    char *word = "SHADOW_";
    char *ptr = strstr(str, word);
    if (ptr!= NULL) {
        return ptr - str;
    }
    return -1;
}

/* return the index of last @, return -1 if none */
int find_last_at(char *str) {
    int len = strlen(str);
    for (int i = len - 1; i >= 0; i--) {
        if (str[i] == '@') {
            return i;
        }
    }
    return -1;
}

void unshadow_avro_password(char* data) {
    /*
     * char data[] = "http://gpadmin:SHADOW_yjJmr0aAgUz2E8jDIpUX4A@localhost:8081";
     * part1 = "http://gpadmin:"
     * part2 = "SHADOW_yjJmr0aAgUz2E8jDIpUX4A" , the real password is 'changeme'
     * part3 = "@localhost:8081"
     */
    int index_of_shadow = find_first_shadow(data);
    int datalen = strlen(data);
    int len_of_shadow_ = 7; /* length of prefix 'SHADOW_' */
    /* if there is no `SHADOW_` in the data, no need to unshadow */
    if (index_of_shadow == -1)
    {
        return;
    }

    int index_of_at = find_last_at(data);
    if (index_of_at == -1)
    {
        elog(ERROR, "kv_confluent_avro: Missing character @ schema registry url with password\n");
    }
    
    StringInfo en_passwd = makeStringInfo();
    StringInfo res = makeStringInfo();
    appendBinaryStringInfo(en_passwd, data + index_of_shadow + len_of_shadow_, index_of_at - index_of_shadow - len_of_shadow_);
    char* passwd = unshadow(en_passwd->data);
    if (strlen(passwd) <= 0)
    {
        elog(ERROR, "unshadow password failed\n");
    }
    appendBinaryStringInfo(res, data, index_of_shadow);
    appendStringInfoString(res, passwd);
    appendStringInfoString(res, data + index_of_shadow + len_of_shadow_ + en_passwd->len);
    snprintf(data, datalen, res->data);

    free(passwd);
}

static char*
get_schema_url(formatter_context* context, format_confluent_avro_params *params)
{
    StringInfo schema_url = makeStringInfo();
    char  schema_url_key[20];
    int postfix = 0;
    while (true)
    {
        bool found = false;
        for (int i = 0; i < context->parameter_count; i++)
        {
            const char* key = context->parameters[i].key;
            sprintf(schema_url_key, "schema_url_%d", postfix);

            if (strcmp(key, schema_url_key) == 0)
            {
                appendStringInfoString(schema_url, context->parameters[i].value);
                found = true;
                postfix++;
                break;
            }
        }
        if (!found)
            break;
    }

    if (schema_url->len == 0)
        elog(ERROR, "kv_confluent_avro: Missing schema registry url\n");

    if (params->shadow_passwd) 
    {
        elog(INFO, "avro schema registry's password is shadowed\n");
        unshadow_avro_password(schema_url->data);
    }
    
    return schema_url->data;
}

static void
parse_params(formatter_context *context, format_confluent_avro_params *params)
{
    /* parse parameters */
    for (int i = 0; i < context->parameter_count; i++) {
        const char *key = context->parameters[i].key;
        const char *val = context->parameters[i].value;
        if (strcmp(key, "bytes_to_base64") == 0 && (strcmp(val, "1") == 0)) {
            params->bytes_to_base64 = true;
        } else if (strcmp(key, "ignore_deserialize_error") == 0 &&
            strcmp(val, "1") == 0) {
            params->ignore_deserialize_error = true;
        } else if (strcmp(key, "schema_ca_path") == 0) {
            params->schema_ca_path = pstrdup(val);
        } else if (strcmp(key, "schema_cert_path") == 0) {
            params->schema_cert_path = pstrdup(val);
        } else if (strcmp(key, "schema_key_path") == 0) {
            params->schema_key_path = pstrdup(val);
        } else if (strcmp(key, "schema_min_tls") == 0) {
            params->schema_min_tls_version = pstrdup(val);
        } else if (strcmp(key, "shadow_passwd") == 0 &&
            strcmp(val, "1") == 0) {
            params->shadow_passwd = true;
        }
    }
}

static confluent_avro_state*
build_confluent_avro_state(formatter_context* context)
{
    confluent_avro_state *state = (confluent_avro_state *)context->user_data;
    if (state==NULL)
    {
        MemoryContext old;
        old = MemoryContextSwitchTo(context->formatter_context);
        state = (confluent_avro_state*)palloc0(sizeof(confluent_avro_state));
        parse_params(context, &state->params);
        context->user_data = state;
        MemoryContextSwitchTo(old);
        init_serdes(get_schema_url(context, &state->params), &state->params);
    }
    state->values = context->values;
    state->nulls = context->nulls;
    return state;

}

void
consume_confluent_avro(char* buf, int len, formatter_context* context)
{
   if (context == NULL)
        elog(ERROR, "consume_confluent_avro: Formatter context is NULL");
    confluent_avro_state *state = build_confluent_avro_state(context);
    unpack_confluent_avro(buf, len, state);
}

static void
init_serdes(const char *schema_registry_url, const format_confluent_avro_params *params)
{
    /* The serdes_handle exists with the same registry url. */
    if (serdes_registry_url != NULL && strcmp(serdes_registry_url, schema_registry_url) == 0)
    {
        return;
    }
    if (serdes_registry_url != NULL)
    {
        free(serdes_registry_url);
        serdes_registry_url = NULL;
    }
    if (serdes_handle != NULL)
    {
        serdes_destroy(serdes_handle);
        serdes_handle = NULL;
    }

    serdes_conf_t *sconf;
    char errstr[512];
    sconf = serdes_conf_new(errstr, sizeof(errstr),
                            "schema.registry.url", schema_registry_url, NULL);
    if (!sconf)
    {
        elog(ERROR, "confluent_avro: Failed to create serdes conf: %s\n", errstr);
    }

#define SERDES_CONF_SET(name, param) \
    if (param) \
    { \
        serdes_err_t se = serdes_conf_set(sconf, name, \
                param, errstr, sizeof(errstr)); \
        if (se) { \
            serdes_conf_destroy(sconf); \
            ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), \
                            errmsg("serdes_conf_set: %s", errstr))); \
        } \
    }

    SERDES_CONF_SET("ssl.ca.location", params->schema_ca_path);
    SERDES_CONF_SET("ssl.certificate.location", params->schema_cert_path);
    SERDES_CONF_SET("ssl.key.location", params->schema_key_path);
    SERDES_CONF_SET("ssl.enabled.min_protocol", params->schema_min_tls_version);

    serdes_handle = serdes_new(sconf, errstr, sizeof(errstr));
    if (!serdes_handle)
    {
        ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR),
                    "confluent_avro: Failed to create serdes handle: %s\n",
                    errstr));
    }
    /* We intent to NOT use palloc here since serdes_registry_url is supposed have the same
     * life cycle as serdes_handle which is malloced in the libserdes.*/
    serdes_registry_url = strdup(schema_registry_url);
}

void
unpack_confluent_avro(char *msgbuf, int msglen, confluent_avro_state *state){
    //extract avro value
    avro_value_t avro = {NULL, NULL};
    serdes_err_t err;
    char errstr[512];
    char *json = NULL;
    serdes_schema_t *schema;

    PG_TRY();
    {
        if (state->params.bytes_to_base64)
        {
            set_avro_get_bytes_hook_base64();
        }
        err = serdes_deserialize_avro(serdes_handle, &avro, &schema,
                                      msgbuf, msglen,
                                      errstr, sizeof(errstr));
        if (err)
        {
            int code = state->params.ignore_deserialize_error ?
                ERRCODE_INVALID_PARAMETER_VALUE :
                ERRCODE_INTERNAL_ERROR;
            ereport(ERROR, (errcode(code),
                            errmsg("Deserialize avro data failed, got error from libserdes: %s", errstr)));
        }

        resolve_decimal(&avro);

        // avro to json
        if (avro_value_to_json(&avro, 1, &json) != 0)
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                            errmsg("avro_value_to_json: %s", avro_strerror())));

        Datum v = PointerGetDatum(cstring_to_text(json));

        state->values[0] = v;
        state->nulls[0] = false;
    }
    PG_CATCH();
    {
        if (avro.iface && avro.self) avro_value_decref(&avro);
        if (json) free(json);
        reset_avro_get_bytes_hook_base64();
        PG_RE_THROW();
    }
    PG_END_TRY();
    if (avro.iface && avro.self) avro_value_decref(&avro);
    if (json) free(json);
    reset_avro_get_bytes_hook_base64();
}

Datum
confluent_avro_import(PG_FUNCTION_ARGS)
{
    HeapTuple             tuple;
    TupleDesc             tupdesc;
    MemoryContext         currentcontext, oldcontext;
    char                  *data_buf;
    size_t                data_cur;
    size_t                data_len;
    confluent_avro_state  *state;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "confluent_avro_import: not called by format manager");

    tupdesc = FORMATTER_GET_TUPDESC(fcinfo);

    if (tupdesc->natts != 1 || TupleDescAttr(tupdesc, 0)->atttypid != JSONOID)
        elog(ERROR, "confluent_avro_import: only support single json column");

    state = (confluent_avro_state *) FORMATTER_GET_USER_CTX(fcinfo);

    if (state == NULL)
    {
        formatter_context fmt_ctx;
        fcinfo_to_formatter_context(fcinfo, &fmt_ctx);

        state = build_confluent_avro_state(&fmt_ctx);
        FORMATTER_SET_USER_CTX(fcinfo, state);
    }

    /* get our input data buf and number of valid bytes in it */
    data_buf = FORMATTER_GET_DATABUF(fcinfo);
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);

    if (data_len - data_cur < sizeof(confluent_avro_message_header))
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);

    confluent_avro_message_header* header = (confluent_avro_message_header*) (data_buf + data_cur);
    if (header->magic != CONFLUENT_AVRO_MESSAGE_HEADER_MAGIC)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, 4); /* Skip 4 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid confluent avro message")));
    }

    if (header->length == 0)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, sizeof(confluent_avro_message_header));
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length confluent avro message")));
    }

    data_cur += sizeof(confluent_avro_message_header);
    if (data_len - data_cur < header->length)
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);

    /* Skip header */
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);
    /*
     * tuple data extraction is done in a separate memory context
     */
    currentcontext = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    oldcontext = MemoryContextSwitchTo(currentcontext);

    char* msgbuf = data_buf + data_cur;
    int msglen = header->length;

    PG_TRY();
    {
        unpack_confluent_avro(msgbuf, msglen, state);
    }
    PG_CATCH();
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, header->length);
        MemoryContextSwitchTo(oldcontext);
        PG_RE_THROW();
    }
    PG_END_TRY();
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);

    /* ======================================================================= */

    MemoryContextSwitchTo(oldcontext);
    tuple = heap_form_tuple(tupdesc, state->values, state->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
