#ifndef GPFMT_DELIMITER_H
#define GPFMT_DELIMITER_H
typedef enum DelimitedSituation
{
    WITHOUT_QUOTE,
    WITH_QUOTE
} DelimitedSituation;

typedef struct {
    TupleDesc desc;
    Datum               *values;
    bool                *nulls;
    FmgrInfo            *conv_functions;
    Oid                 *typioparams;
    char*               delimiter;
    char*               eol_prefix;
    char*               eol;
    char*               quote;
    char*               escape;
    char*               quote_delimiter;//these two only for searching for border, not in the config file
    char*               quote_eol;
    uint32_t            length;
    /*
      when handling multiple line with one header, one line one call,
      so we need remember the pos of next line in header's length next time.
    */
    uint32_t            current_pos;
    bool                length_validated; // If the header length is already validated, remember to not validate it again.
    int                 nColumns;
    DelimitedSituation  situation;

    int			    external_encoding;	   /* remote side's character encoding */
    FmgrInfo   *enc_conversion_proc;   /* conv proc from exttbl encoding to
                                          server or the other way around */
} format_delimiter_state;

extern void
unpack_delimited(char *data, int len, format_delimiter_state *myData);
#endif
