#include "gpfmt_gpss.h"
#include "gpfmt_text.h"

Datum text_import(PG_FUNCTION_ARGS);

#define RESET_LINEBUF(cstate) \
(cstate)->line_buf.len = 0; \
(cstate)->line_buf.data[0] = '\0'; \
(cstate)->line_buf.cursor = 0;

#define RESET_ATTRBUF \
cstate->attribute_buf.len = 0; \
cstate->attribute_buf.data[0] = '\0'; \
cstate->attribute_buf.cursor = 0;

void eolStrToType(format_text_state* state)
{
    if (pg_strcasecmp(state->readState.eol_str, "lf") == 0)
    {
        state->readState.eol_type = EOL_LF;
        state->readState.eol_ch[0] = '\n';
        state->readState.eol_ch[1] = '\0';
    }
    else if (pg_strcasecmp(state->readState.eol_str, "cr") == 0)
    {
        state->readState.eol_type = EOL_CR;
        state->readState.eol_ch[0] = '\r';
        state->readState.eol_ch[1] = '\0';
    }
    else if (pg_strcasecmp(state->readState.eol_str, "crlf") == 0)
    {
        state->readState.eol_type = EOL_CRLF;
        state->readState.eol_ch[0] = '\r';
        state->readState.eol_ch[1] = '\n';

    }
    else
        ereport(ERROR,
                (errcode(ERRCODE_INTERNAL_ERROR),
                        errmsg("internal error in eolStrToType. Trying to set NEWLINE %s",
                               state->readState.eol_str)));
}

void
process_options(FunctionCallInfo fcinfo, format_text_state* state)
{
    char* delimiter = NULL;
    int nargs = FORMATTER_GET_NUM_ARGS(fcinfo);

    state->conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    state->typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);
    state->readState.need_transcoding = ((FormatterData*) fcinfo->context)->fmt_needs_transcoding;
    state->readState.client_encoding = FORMATTER_GET_EXTENCODING(fcinfo);
    state->readState.custom_formatter_func = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);

    for (int i = 1; i <= nargs; i++)
    {
        char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
        if (pg_strcasecmp(key, "delimiter") == 0)
        {
            state->readState.delim = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);
        }
        else if (pg_strcasecmp(key, "newline") == 0)
        {
            state->readState.eol_str = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);
        }
        else if (pg_strcasecmp(key, "escape") == 0)
        {
            state->readState.escape = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);
        }
        else if (pg_strcasecmp(key, "fill_missing_fields") == 0)
        {
            if (pg_strcasecmp(FORMATTER_GET_NTH_ARG_VAL(fcinfo, i), "true") == 0)
                state->readState.fill_missing = true;
        }
        else if (pg_strcasecmp(key, "null") == 0)
        {
            state->readState.null_print = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);

            /*
             * MPP-2010: unfortunately serialization function doesn't
             * distinguish between 0x0 and empty string. Therefore we
             * must assume that if NULL AS was indicated and has no value
             * the actual value is an empty string.
             */
            if(!state->readState.null_print)
                state->readState.null_print = "";
        }
        else if (pg_strcasecmp(key, "header") == 0) 
        /* Add this option for future useage */
        {
            if (pg_strcasecmp(FORMATTER_GET_NTH_ARG_VAL(fcinfo, i), "true") == 0)
                state->readState.header = true;
        }
        else
            elog(ERROR, "option \"%s\" not recognized", key);
    }

    /* missing delimiter */
    if (!state->readState.delim)
    {
        state->readState.delim = "\t";
    }

    /* missing escape */
    if (!state->readState.escape)
    {
        state->readState.escape = "\\";            /* default escape for text mode */
    }

    if (pg_strcasecmp(state->readState.escape, "off") == 0)
        state->readState.escape_off = true;
    else if(strlen(state->readState.escape) > 1)
    {
        elog(ERROR, "escape must be a single character, or [OFF/off] to disable escapes");
    }

    if (pg_strcasecmp(state->readState.delim, "off") == 0)
        state->readState.delimiter_off = true;
    else if(strlen(state->readState.delim) > 1)
    {
        elog(ERROR, "delimiter must be a single ASCII character, or 'off'");
    }

    if (!state->readState.null_print)
        state->readState.null_print = "\\N";
    state->readState.null_print_len = strlen(state->readState.null_print);

    /* convert EOL string to type */
    if (state->readState.eol_str)
    {
        eolStrToType(state);
    }

    // TODO: Validate parameter conflicts.
    // in gpdb5, ValidateControlChars
    // in gpdb6, ProcessCopyOptions
}

/*
 * concatenate_eol
 *
 * add end of line chars to end line buf.
 *
 */
static void concatenate_eol(TextReadStateData* cstate)
{
    switch (cstate->eol_type)
    {
        case EOL_LF:
            appendStringInfo(&cstate->line_buf, "\n");
            break;
        case EOL_CR:
            appendStringInfo(&cstate->line_buf, "\r");
            break;
        case EOL_CRLF:
            appendStringInfo(&cstate->line_buf, "\r\n");
            break;
        case EOL_UNKNOWN:
            appendStringInfo(&cstate->line_buf, "\n");
            break;
    }
}

/*
 * refer to CopyCheckIsLastLine
 * This routine checks if the line being looked at is the last line of data.
 * If it is, it makes sure that this line is terminated with an EOL. We must
 * do this check in order to support files that don't end up EOL before EOF,
 * because we want to treat that last line as normal - and be able to pre
 * process it like the other lines (remove metadata chars, encoding conversion).
 *
 * See MPP-4406 for an example of why this is needed.
 *
 * Notice: if line_buf is empty, no need to add EOL
 */
static bool check_is_last_line(TextReadStateData* cstate)
{
    if (cstate->fe_eof && cstate->line_buf.len > 0) /*we dn not know if fe_eof because the value cannot be passed in */
    {
        concatenate_eol(cstate);
        return true;
    }

    return false;
}

/*
 * Detected the eol type by looking at the first data row.
 * Possible eol types are NL, CR, or CRNL. If eol type was
 * detected, it is set and a boolean true is returned to
 * indicated detection was successful. If the first data row
 * is longer than the input buffer, we return false and will
 * try again in the next buffer.
 * Refer to DetectLineEnd()
 */
static bool
detect_line_end(TextReadStateData* state, size_t bytesread)
{
    int			index = 0;
    char		c;

    /* if user specified NEWLINE we should never be here */
    Assert(!state->eol_str);

    while (index < bytesread)
    {
        c = state->raw_buf[index];

        if (c == '\n')
        {
            state->eol_type = EOL_LF;
            state->eol_ch[0] = '\n';
            state->eol_ch[1] = '\0';
            return true;
        }
        if (c == '\r')
        {
            if (state->raw_buf[index + 1] == '\n')		/* always safe */
            {
                state->eol_type = EOL_CRLF;
                state->eol_ch[0] = '\r';
                state->eol_ch[1] = '\n';
            }
            else
            {
                state->eol_type = EOL_CR;
                state->eol_ch[0] = '\r';
                state->eol_ch[1] = '\0';
            }
            return true;
        }
        index++;
    }

    return false;
}

/*
 * When Done reading a complete data line set input row number for error report
 * purposes and convert it to server encoding if transcoding is
 * needed.
 * refer to preProcessDataLine()
 */
static
void preprocess_data_line(TextReadStateData* cstate)
{
    char	   *cvt;
    bool		force_transcoding = false;

    /*
     * Increment line count by 1
     */
    cstate->cur_lineno++;

    if (cstate->need_transcoding)
    {
        cvt = (char *) pg_custom_to_server(cstate->line_buf.data,
                                           cstate->line_buf.len,
                                           cstate->client_encoding,
                                           cstate->enc_conversion_proc);

        if (cvt != cstate->line_buf.data)
        {
            /* transfer converted data back to line_buf */
            RESET_LINEBUF(cstate);
            appendBinaryStringInfo(&cstate->line_buf, cvt, strlen(cvt));
            pfree(cvt);
        }
    }
    /* indicate that line buf is in server encoding */
    cstate->line_buf_converted = true;
}

/*
 * The following are custom versions of the string function strchr().
 * As opposed to the original strchr which searches through
 * a string until the target character is found, or a NULL is
 * found, this version will not return when a NULL is found.
 * Instead it will search through a pre-defined length of
 * bytes and will return only if the target character(s) is reached.
 *
 * If our client encoding is not a supported server encoding, we
 * know that it is not safe to look at each character as trailing
 * byte in a multibyte character may be a 7-bit ASCII equivalent.
 * Therefore we use pg_encoding_mblen to skip to the end of the
 * character.
 *
 * returns:
 *	 pointer to c - if c is located within the string.
 *	 NULL - if c was not found in specified length of search. Note:
 *			this DOESN'T mean that a '\0' was reached.
 *
 * Refer to scanTextLine
 */
char *
scan_text_line(TextReadStateData* cstate, const char *s, char eol, size_t len)
{
    if (!cstate->line_buf_converted)
    {
        int			mblen;
        const char *end = s + len;

        /* we may need to skip the end of a multibyte char from the previous buffer */
        s += cstate->missing_bytes;

        mblen = pg_encoding_mblen(cstate->client_encoding, s);

        for (; *s != eol && s < end; s += mblen)
            mblen = pg_encoding_mblen(cstate->client_encoding, s);

        /*
         * MPP-10802
         * if last char is a partial mb char (the rest of its bytes are in the next
         * buffer) save # of missing bytes for this char and skip them next time around
         */
        cstate->missing_bytes = (s > end ? s - end : 0);

        return ((*s == eol) ? (char *) s : NULL);
    }
    else
        return memchr(s, eol, len);
}

/*
 * Finds the next TEXT line that is in the input buffer and loads
 * it into line_buf. Returns an indication if the line that was read
 * is complete (if an unescaped line-end was encountered). If we
 * reached the end of buffer before the whole line was written into the
 * line buffer then returns false.
 *
 * reference to function CopyReadLineText() in GPDB5
 */
/*
 * Since the line parser is hard to read. 
 * The following comments may help.
 *
 * char *raw_buf: buffer start postion
 *     at|
 *	 |___________xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx|
 * 		     |					     at|
 * 		     |			int data_len:total bytes of the buffer.
 *		     |
 *		   at|
 * 		int raw_buf_index: number of bytes offset where the data start
 *
 * The read_line_text is to find a line delimiter.
 * Before parsing, we don't know the line delimiter, so we have to search for
 * the first line delimiter.
 * 1. find \r \n \r\n
 * 2. cannot find and the bytesread is 65535 or verylarge
 * (seldom in usual, not considered) 
 * 3. cannot find because only one line and without \n or \r.
 *
 * Then using the parsed eol_type and eol_ch[0] to find the line delimiter.
 * It is kind of difficult when eol_type is EOL_CRLF. Because the first \r
 * may be in the last line buffer, and the \n is in the beginning of raw_buffer
 *
 * The preprocess_data_line is kind of important, because it makes the line 
 * data safe to be printed. So when the line data contains '\0' data or any
 * illegal char, it will throw error info.
 *
 * After all the line is safe, it is copied to line_buf.
 * */
bool read_line_text(TextReadStateData* cstate, size_t bytesread)
{
    int			linesize;
    char		escapec = '\0';

    /* mark that encoding conversion hasn't occurred yet */
    cstate->line_buf_converted = false;

    /*
     * set the escape char for text format ('\\' by default).
     */
    escapec = cstate->escape[0];

    if (cstate->raw_buf_index >= bytesread)
    {
        cstate->raw_buf_done = true;
        cstate->line_done = check_is_last_line(cstate);
        if (cstate->line_done)
            preprocess_data_line(cstate);
        return cstate->line_done;
    }

    cstate->begloc = cstate->raw_buf + cstate->raw_buf_index;

    /*
     * Detect end of line type if not already detected.
     */
    if (cstate->eol_type == EOL_UNKNOWN)
    {
        if (!detect_line_end(cstate, bytesread))
        {
            /* load entire input buffer into line buf, and quit */
            appendBinaryStringInfo(&cstate->line_buf, cstate->raw_buf, bytesread);
            cstate->raw_buf_index += bytesread;
            cstate->raw_buf_done = true;
            cstate->line_done = check_is_last_line(cstate);

            if (cstate->line_done)
                preprocess_data_line(cstate);/* case 3 */

            return cstate->line_done;
        }
        /* case 1 */
    }
    /*
     * Special case: eol is CRNL, last byte of previous buffer was an
     * unescaped CR and 1st byte of current buffer is NL. We check for
     * that here.
     */
    if (cstate->eol_type == EOL_CRLF)
    {
        /* if we started scanning from the 1st byte of the buffer */
        if (cstate->begloc == cstate->raw_buf)
        {
            /* and had a CR in last byte of prev buf */
            if (cstate->cr_in_prevbuf)
            {
                /*
                 * if this 1st byte in buffer is 2nd byte of line end sequence
                 * (linefeed)
                 */
                if (*(cstate->begloc) == cstate->eol_ch[1])
                {
                    /*
                    * load that one linefeed byte and indicate we are done
                    * with the data line
                    */
                    appendBinaryStringInfo(&cstate->line_buf, cstate->begloc, 1);
                    cstate->raw_buf_index++;
                    cstate->begloc++;
                    cstate->cr_in_prevbuf = false;
                    preprocess_data_line(cstate);

                    if (cstate->raw_buf_index >= bytesread)
                    {
                        cstate->raw_buf_done = true;
                    }
                    return true;
                }
            }

            cstate->cr_in_prevbuf = false;
        }
    }

    /*
     * (we need a loop so that if eol_ch is found, but prev ch is backslash,
     * we can search for the next eol_ch)
     */
    while (true)
    {
        /* reached end of buffer */
        if ((cstate->endloc =
                scan_text_line(cstate, cstate->begloc, cstate->eol_ch[0], bytesread - cstate->raw_buf_index)) == NULL)
        {
            linesize = bytesread - (cstate->begloc - cstate->raw_buf);
            appendBinaryStringInfo(&cstate->line_buf, cstate->begloc, linesize);
            cstate->raw_buf_index += linesize;

            if (cstate->eol_type == EOL_CRLF && cstate->line_buf.len > 1)
            {
                char *last_ch = cstate->line_buf.data + cstate->line_buf.len - 1; /* before terminating \0 */

                if (*last_ch == '\r')
                    cstate->cr_in_prevbuf = true;
            }

            cstate->line_done = check_is_last_line(cstate);
            cstate->raw_buf_done = true;

            break;
        }
        else
            /* found the 1st eol ch in raw_buf. */
        {
            bool		eol_found = true;

            /*
             * Load that piece of data (potentially a data line) into the line buffer,
             * and update the pointers for the next scan.
             */
            linesize = cstate->endloc - cstate->begloc + 1;
            appendBinaryStringInfo(&cstate->line_buf, cstate->begloc, linesize);
            cstate->raw_buf_index += linesize;
            cstate->begloc = cstate->endloc + 1;

            if (cstate->eol_type == EOL_CRLF)
            {
                /* check if there is a '\n' after the '\r' */
                if (cstate->raw_buf_index < bytesread && *(cstate->endloc + 1) == '\n')
                {
                    /* this is a line end */
                    appendBinaryStringInfo(&cstate->line_buf, cstate->begloc, 1);		/* load that '\n' */
                    cstate->raw_buf_index++;
                    cstate->begloc++;
                }
                    /* no data left, may in next buf*/
                else if (cstate->raw_buf_index >= bytesread)
                {
                    cstate->cr_in_prevbuf = true;
                    eol_found = false;
                }
                else
                {
                    /* just a CR, not a line end */
                    eol_found = false;
                }
            }

            /*
             * in some cases, this end of line char happens to be the
             * last character in the buffer. we need to catch that.
             */
            if (cstate->raw_buf_index >= bytesread)
                cstate->raw_buf_done = true;

            /*
             * if eol was found, and it isn't escaped, line is done
             */
            if (eol_found)
            {
                cstate->line_done = true;
                break;
            }
            else
            {
                /* stay in the loop and process some more data. */
                cstate->line_done = false;

                /* no data left, retuen false */
                if (cstate->raw_buf_done)
                {
                    return false;
                }
            }

        }						/* end of found eol_ch */
    }

    /* Done reading a complete line. Do pre processing of the raw input data */
    if (cstate->line_done)
        preprocess_data_line(cstate);

    /*
     * check if this line is an end marker -- "\."
     */
    cstate->end_marker = false;

    switch (cstate->eol_type)
    {
        case EOL_LF:
            if (!strcmp(cstate->line_buf.data, "\\.\n"))
                cstate->end_marker = true;
            break;
        case EOL_CR:
            if (!strcmp(cstate->line_buf.data, "\\.\r"))
                cstate->end_marker = true;
            break;
        case EOL_CRLF:
            if (!strcmp(cstate->line_buf.data, "\\.\r\n"))
                cstate->end_marker = true;
            break;
        case EOL_UNKNOWN:
            break;
    }

    return cstate->line_done;
}

/*
 * Read a single attribute line when delimiter is 'off'. This is a fast track -
 * we copy the entire line buf into the attribute buf, check for null value,
 * and we're done.
 *
 * Note that no equivalent function exists for CSV, as in CSV we still may
 * need to parse quotes etc. so the functionality of delimiter_off is inlined
 * inside of CopyReadAttributesCSV
 *
 * Refer to CopyReadAttributesTextNoDelim
 */
static void
read_attributes_text_no_delim(TextReadStateData *cstate, bool *nulls, int num_phys_attrs,
                              int attnum)
{
    int 	len = 0;

    Assert(num_phys_attrs == 1);

    /* don't count eol char(s) in attr len calculation */
    len = cstate->line_buf.len - 1;

    if (cstate->eol_type == EOL_CRLF)
        len--;

    /* check if this is a NULL value or data value (assumed NULL) */
    if (len == cstate->null_print_len &&
        strncmp(cstate->line_buf.data, cstate->null_print, len) == 0)
        nulls[attnum - 1] = true;
    else
        nulls[attnum - 1] = false;

    appendBinaryStringInfo(&cstate->attribute_buf, cstate->line_buf.data, len);
}

/*
 *	Return decimal value for a hexadecimal digit.
 *	Refer to GetDecimalFromHex
 */
static int
get_decimal_from_hex(char hex)
{
    if (isdigit((unsigned char) hex))
        return hex - '0';
    else
        return tolower((unsigned char) hex) - 'a' + 10;
}

/*
 * Read all TEXT attributes. Attributes are parsed from line_buf and
 * inserted (all at once) to attribute_buf, while saving pointers to
 * each attribute's starting position.
 *
 * When this routine finishes execution both the nulls array and
 * the attr_offsets array are updated. The attr_offsets will include
 * the offset from the beginning of the attribute array of which
 * each attribute begins. If a specific attribute is not used for this
 * COPY command (ommitted from the column list), a value of 0 will be assigned.
 * For example: for table foo(a,b,c,d,e) and COPY foo(a,b,e)
 * attr_offsets may look something like this after this routine
 * returns: [0,20,0,0,55]. That means that column "a" value starts
 * at byte offset 0, "b" in 20 and "e" in 55, in attribute_buf.
 *
 * In the attribute buffer (attribute_buf) each attribute
 * is terminated with a '\0', and therefore by using the attr_offsets
 * array we could point to a beginning of an attribute and have it
 * behave as a C string, much like previously done in COPY.
 *
 * Another aspect to improving performance is reducing the frequency
 * of data load into buffers. The original COPY read attribute code
 * loaded a character at a time. In here we try to load a chunk of data
 * at a time. Usually a chunk will include a full data row
 * (unless we have an escaped delim). That effectively reduces the number of
 * loads by a factor of number of bytes per row. This improves performance
 * greatly, unfortunately it add more complexity to the code.
 *
 * Global participants in parsing logic:
 *
 * line_buf.cursor -- an offset from beginning of the line buffer
 * that indicates where we are about to begin the next scan. Note that
 * if we have WITH OIDS or if we ran CopyExtractRowMetaData this cursor is
 * already shifted and is not in the beginning of line buf anymore.
 *
 * attribute_buf.cursor -- an offset from the beginning of the
 * attribute buffer that indicates where the current attribute begins.
 *
 * Refer to CopyReadAttributesText
 *
 */
void
read_attributes_text(format_text_state* state)
{
    bool       *nulls = state->nulls;
    int        *attr_offsets = state->attr_offsets;
    int         num_phys_attrs = state->nColumns;
    TextReadStateData *cstate = &state->readState;
    char		delimc = cstate->delim[0];		/* delimiter character */
    char		escapec = cstate->escape[0];	/* escape character    */
    char	   *scan_start;		/* pointer to line buffer for scan start. */
    char	   *scan_end;		/* pointer to line buffer where char was found */
    char	   *stop;
    char	   *scanner;
    int			attr_pre_len = 0;/* attr raw len, before processing escapes */
    int			attr_post_len = 0;/* current attr len after escaping */
    int			m;				/* attribute index being parsed */
    int			bytes_remaining;/* num bytes remaining to be scanned in line
								 * buf */
    int			chunk_start;	/* offset to beginning of line chunk to load */
    int			chunk_len = 0;	/* length of chunk of data to load to attr buf */
    int			oct_val;		/* byte value for octal escapes */
    int			hex_val;
    int			attnum = 0;		/* attribute number being parsed */
    int			attribute = 1;
    bool		saw_high_bit = false;
    ListCell   *cur;			/* cursor to attribute list used for this COPY */

    /* init variables for attribute scan */
    RESET_ATTRBUF;


    /* cursor is now > 0 if we copy WITH OIDS */
    scan_start = cstate->line_buf.data + cstate->line_buf.cursor;
    chunk_start = cstate->line_buf.cursor;

    cur = list_head(state->attnumlist);

    /* check for zero column table case */
    if(num_phys_attrs > 0)
    {
        attnum = lfirst_int(cur);
        m = attnum - 1;
    }

    if (cstate->escape_off)
        escapec = delimc;		/* look only for delimiters, escapes are
								 * disabled */

    /* have a single column only and no delim specified? take the fast track */
    if (cstate->delimiter_off)
    {
        read_attributes_text_no_delim(cstate, nulls, num_phys_attrs,
                                      attnum);
        return;
    }

    /*
     * Scan through the line buffer to read all attributes data
     */
    while (cstate->line_buf.cursor < cstate->line_buf.len)
    {
        bytes_remaining = cstate->line_buf.len - cstate->line_buf.cursor;
        stop = scan_start + bytes_remaining;
        /*
         * We can eliminate one test (for length) in the loop by replacing the
         * last byte with the delimiter.  We need to remember what it was so we
         * can replace it later.
         */
        char  endchar = *(stop-1);
        *(stop-1) = delimc;

        /* Find the next of: delimiter, or escape, or end of buffer */
        for (scanner = scan_start; *scanner != delimc && *scanner != escapec; scanner++)
            ;
        if (scanner == (stop-1) && endchar != delimc)
        {
            if (endchar != escapec)
                scanner++;
        }
        *(stop-1) = endchar;

        scan_end = (*scanner != '\0' ? (char *) scanner : NULL);

        if (scan_end == NULL)
        {
            /* GOT TO END OF LINE BUFFER */

            if (cur == NULL)
                ereport(ERROR,
                        (errcode(ERRCODE_BAD_COPY_FILE_FORMAT),
                                errmsg("extra data after last expected column")));

            attnum = lfirst_int(cur);
            m = attnum - 1;

            /* don't count eol char(s) in attr and chunk len calculation */
            if (cstate->eol_type == EOL_CRLF)
            {
                attr_pre_len += bytes_remaining - 2;
                chunk_len = cstate->line_buf.len - chunk_start - 2;
            }
            else
            {
                attr_pre_len += bytes_remaining - 1;
                chunk_len = cstate->line_buf.len - chunk_start - 1;
            }

            /* check if this is a NULL value or data value (assumed NULL) */
            if (attr_pre_len == cstate->null_print_len
                &&
                strncmp(cstate->line_buf.data + cstate->line_buf.len
                        - attr_pre_len - (cstate->eol_type == EOL_CRLF ? 2 : 1),
                        cstate->null_print, attr_pre_len) == 0)
                nulls[m] = true;
            else
                nulls[m] = false;

            attr_offsets[m] = cstate->attribute_buf.cursor;


            /* load the last chunk, the whole buffer in most cases */
            appendBinaryStringInfo(&cstate->attribute_buf, cstate->line_buf.data + chunk_start, chunk_len);

            cstate->line_buf.cursor += attr_pre_len + 2;		/* skip eol char and
														 * '\0' to exit loop */

            /*
             * line is done, but do we have more attributes to process?
             *
             * normally, remaining attributes that have no data means ERROR,
             * however, with FILL MISSING FIELDS remaining attributes become
             * NULL. since attrs are null by default we leave unchanged and
             * avoid throwing an error, with the exception of empty data lines
             * for multiple attributes, which we intentionally don't support.
             */
            if (lnext(cur) != NULL)
            {
                if (!cstate->fill_missing)
                    ereport(ERROR,
                            (errcode(ERRCODE_BAD_COPY_FILE_FORMAT),
                                    errmsg("missing data for column \"%s\"",
                                           NameStr(TupleDescAttr(state->desc, lfirst_int(lnext(cur)) - 1)->attname))));

                else if (attribute == 1 && attr_pre_len == 0)
                    ereport(ERROR,
                            (errcode(ERRCODE_BAD_COPY_FILE_FORMAT),
                                    errmsg("missing data for column \"%s\", found empty data line",
                                           NameStr(TupleDescAttr(state->desc, lfirst_int(lnext(cur)) - 1)->attname))));
            }
        }
        else
            /* FOUND A DELIMITER OR ESCAPE */
        {
            if (cur == NULL)
                ereport(ERROR,
                        (errcode(ERRCODE_BAD_COPY_FILE_FORMAT),
                                errmsg("extra data after last expected column")));

            if (*scan_end == delimc)	/* found a delimiter */
            {
                attnum = lfirst_int(cur);
                m = attnum - 1;

                /* (we don't include the delimiter ch in length) */
                attr_pre_len += scan_end - scan_start;
                attr_post_len += scan_end - scan_start;

                /* check if this is a null print or data (assumed NULL) */
                if (attr_pre_len == cstate->null_print_len &&
                    strncmp(scan_end - attr_pre_len, cstate->null_print, attr_pre_len) == 0)
                    nulls[m] = true;
                else
                    nulls[m] = false;

                /* set the pointer to next attribute position */
                attr_offsets[m] = cstate->attribute_buf.cursor;

                /*
                 * update buffer cursors to our current location, +1 to skip
                 * the delimc
                 */
                cstate->line_buf.cursor = scan_end - cstate->line_buf.data + 1;
                cstate->attribute_buf.cursor += attr_post_len + 1;

                /* prepare scan for next attr */
                scan_start = cstate->line_buf.data + cstate->line_buf.cursor;
                cur = lnext(cur);
                attr_pre_len = 0;
                attr_post_len = 0;

                attribute++;
            }
            else
                /* found an escape character */
            {
                char		nextc = *(scan_end + 1);
                char		newc;
                int			skip = 2;

                chunk_len = (scan_end - cstate->line_buf.data) - chunk_start + 1;

                /* load a chunk of data */
                appendBinaryStringInfo(&cstate->attribute_buf, cstate->line_buf.data + chunk_start, chunk_len);

                switch (nextc)
                {
                    case '0':
                    case '1':
                    case '2':
                    case '3':
                    case '4':
                    case '5':
                    case '6':
                    case '7':
                        /* handle \013 */
                        oct_val = OCTVALUE(nextc);
                        nextc = *(scan_end + 2);

                        /*
                         * (no need for out bad access check since line if
                         * buffered)
                         */
                        if (ISOCTAL(nextc))
                        {
                            skip++;
                            oct_val = (oct_val << 3) + OCTVALUE(nextc);
                            nextc = *(scan_end + 3);
                            if (ISOCTAL(nextc))
                            {
                                skip++;
                                oct_val = (oct_val << 3) + OCTVALUE(nextc);
                            }
                        }
                        newc = oct_val & 0377;	/* the escaped byte value */
                        if (IS_HIGHBIT_SET(newc))
                            saw_high_bit = true;
                        break;
                    case 'x':
                        /* Handle \x3F */
                        hex_val = 0; /* init */
                        nextc = *(scan_end + 2); /* get char after 'x' */

                        if (isxdigit((unsigned char)nextc))
                        {
                            skip++;
                            hex_val = get_decimal_from_hex(nextc);
                            nextc = *(scan_end + 3); /* get second char */

                            if (isxdigit((unsigned char)nextc))
                            {
                                skip++;
                                hex_val = (hex_val << 4) + get_decimal_from_hex(nextc);
                            }
                            newc = hex_val & 0xff;
                            if (IS_HIGHBIT_SET(newc))
                                saw_high_bit = true;
                        }
                        else
                        {
                            newc = 'x';
                        }
                        break;

                    case 'b':
                        newc = '\b';
                        break;
                    case 'f':
                        newc = '\f';
                        break;
                    case 'n':
                        newc = '\n';
                        break;
                    case 'r':
                        newc = '\r';
                        break;
                    case 't':
                        newc = '\t';
                        break;
                    case 'v':
                        newc = '\v';
                        break;
                    default:
                        if (nextc == delimc)
                            newc = delimc;
                        else if (nextc == escapec)
                            newc = escapec;
                        else
                        {
                            /* no escape sequence found. it's a lone escape */

                            bool next_is_eol = ((nextc == '\n' && cstate->eol_type == EOL_LF) ||
                                                (nextc == '\r' && (cstate->eol_type == EOL_CR ||
                                                                   cstate->eol_type == EOL_CRLF)));

                            if(!next_is_eol)
                            {
                                /* take next char literally */
                                newc = nextc;
                            }
                            else
                            {
                                /* there isn't a next char (end of data in line). we keep the
                                 * backslash as a literal character. We don't skip over the EOL,
                                 * since we don't support escaping it anymore (unlike PG).
                                 */
                                newc = escapec;
                                skip--;
                            }
                        }

                        break;
                }

                /* update to current length, add escape and escaped chars  */
                attr_pre_len += scan_end - scan_start + 2;
                /* update to current length, escaped char */
                attr_post_len += scan_end - scan_start + 1;

                /*
                 * Need to get rid of the escape character. This is done by
                 * loading the chunk up to including the escape character
                 * into the attribute buffer. Then overwriting the escape char
                 * with the escaped sequence or char, and continuing to scan
                 * from *after* the char than is after the escape in line_buf.
                 */
                *(cstate->attribute_buf.data + cstate->attribute_buf.len - 1) = newc;
                cstate->line_buf.cursor = scan_end - cstate->line_buf.data + skip;
                scan_start = scan_end + skip;
                chunk_start = cstate->line_buf.cursor;
                chunk_len = 0;
            }

        }						/* end delimiter/backslash */

    }							/* end line buffer scan. */

    /*
     * Replace all delimiters with NULL for string termination.
     * NOTE: only delimiters (NOT necessarily all delimc) are replaced.
     * Example (delimc = '|'):
     * - Before:  f  1	|  f  \|  2  |	f  3
     * - After :  f  1 \0  f   |  2 \0	f  3
     */
    for (attribute = 0; attribute < num_phys_attrs; attribute++)
    {
        if (attr_offsets[attribute] != 0)
            *(cstate->attribute_buf.data + attr_offsets[attribute] - 1) = '\0';
    }

    /*
     * MPP-6816
     * If any attribute has a de-escaped octal or hex sequence with a
     * high bit set, we check that the changed attribute text is still
     * valid WRT encoding. We run the check on all attributes since
     * such octal sequences are so rare in client data that it wouldn't
     * affect performance at all anyway.
     */
    if(saw_high_bit)
    {
        for (attribute = 0; attribute < num_phys_attrs; attribute++)
        {
            char *fld = cstate->attribute_buf.data + attr_offsets[attribute];
            pg_verifymbstr(fld, strlen(fld), false);
        }
    }
}

static format_text_state*
build_format_text_state(FunctionCallInfo fcinfo)
{
    format_text_state *fmt_state;
    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);

    fmt_state = (format_text_state*)palloc0(sizeof(format_text_state));
    fmt_state->desc = desc;
    fmt_state->nColumns = desc->natts;
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * fmt_state->nColumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * fmt_state->nColumns);
    fmt_state->attr_offsets = (int *) palloc(fmt_state->nColumns * sizeof(int));
    fmt_state->attnumlist = NIL;

    /* Generate default column list */
    for (int i = 0; i < fmt_state->nColumns; i++)
    {
        if (TupleDescAttr(fmt_state->desc, i)->attisdropped)
            continue;
        fmt_state->attnumlist = lappend_int(fmt_state->attnumlist, i + 1);
    }

    process_options(fcinfo, fmt_state);

    return fmt_state;
}

Datum
text_import(PG_FUNCTION_ARGS) {
    HeapTuple tuple;
    TupleDesc tupdesc;
    MemoryContext m, oldcontext;
    char *data_buf;
    size_t data_cur;
    size_t data_len;
    int    ncolumns = 0;
    int line_datalen = 0;
    format_text_state *myData;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "text_import: not called by format manager");

    tupdesc = FORMATTER_GET_TUPDESC(fcinfo);

    ncolumns = tupdesc->natts;
    myData = (format_text_state *) FORMATTER_GET_USER_CTX(fcinfo);
    data_buf = FORMATTER_GET_DATABUF(fcinfo);
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);
    if (myData == NULL)
    {
        myData = build_format_text_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, myData);
        myData->readState.raw_buf_done = false;
        initStringInfo(&myData->readState.attribute_buf);
        initStringInfo(&myData->readState.line_buf);
    }
    myData->readState.raw_buf = data_buf;
    myData->readState.raw_buf_index = data_cur;
    myData->readState.fe_eof = FORMATTER_GET_SAW_EOF(fcinfo);

    if (myData->desc->natts != ncolumns)
        elog(ERROR, "text_import: unexpected change of output record type");

    /* get our input data buf and number of valid bytes in it */

    /* start clean */
    MemSet(myData->values, 0, ncolumns * sizeof(Datum));
    MemSet(myData->nulls, true, ncolumns * sizeof(bool));
    MemSet(myData->attr_offsets, 0, ncolumns * sizeof(int));
    /*
     * tuple data extraction is done in a separate memory context
     */
    m = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    oldcontext = MemoryContextSwitchTo(m);

    PG_TRY();
    {
        /* read one line data
         * if succeed in reading one line, set cursor to next line, and parse data.
         * if failed in reading one line, return FMT_NEED_MORE_DATA to ask for more data.
         */
        if (!read_line_text(&myData->readState, data_len))
        {
            FORMATTER_SET_DATACURSOR(fcinfo, myData->readState.raw_buf_index);
            MemoryContextSwitchTo(oldcontext);
            FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
        }

        read_attributes_text(myData);
        /*
         * suppose char* one_line_buf contains one line data.
         * Then begin to parse the one line data and split it into fields,
         * and form values[] and nulls[]
         */
        for (int index = 0; index < myData->nColumns; index++)
        {
            char *string;
            bool isnull = myData->nulls[index];
            myData->readState.processed = index+1;
            string = myData->readState.attribute_buf.data + myData->attr_offsets[index];
            if(!isnull)
            {
                myData->values[index] = InputFunctionCall(&myData->conv_functions[index], string,
                                                  myData->typioparams[index],
                                                  TupleDescAttr(myData->desc, index)->atttypmod);
                myData->nulls[index] = false;
            }
            myData->readState.processed = 0;
        }
    }
    PG_CATCH();
    {
        MemoryContextSwitchTo(oldcontext);
        /*add error message like text format handling, but this info has to be printed in a new line*/
        if (myData->readState.eol_type == EOL_CRLF)
             myData->readState.line_buf.data[myData->readState.line_buf.len-2] = '\0';
        else
             myData->readState.line_buf.data[myData->readState.line_buf.len-1] = '\0';
        if(myData->readState.processed == 0)
            errcontext("Error lineno %d \"%s\"", myData->readState.cur_lineno, 
                myData->readState.line_buf.data); 
        else
            errcontext("Error lineno %d colunm %s", myData->readState.cur_lineno,
                    TupleDescAttr(myData->desc, myData->readState.processed - 1)->attname.data);

        myData->readState.processed = 0;
        FORMATTER_SET_BAD_ROW_NUM(fcinfo, myData->readState.cur_lineno);
        line_datalen = myData->readState.raw_buf_index - data_cur;
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, line_datalen);
        FORMATTER_SET_BYTE_NUMBER(fcinfo, line_datalen);
        RESET_LINEBUF(&myData->readState);
        PG_RE_THROW();
    }
    PG_END_TRY();

    RESET_LINEBUF(&myData->readState);
    MemoryContextSwitchTo(oldcontext);
    FORMATTER_SET_DATACURSOR(fcinfo, myData->readState.raw_buf_index);
    tuple = heap_form_tuple(tupdesc, myData->values, myData->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}

