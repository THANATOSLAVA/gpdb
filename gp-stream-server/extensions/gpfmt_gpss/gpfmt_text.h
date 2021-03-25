#ifndef GPFMT_TEXT_H
#define GPFMT_TEXT_H

/*
 *	Represents the end-of-line terminator type of the input
 */
typedef enum EolType
{
    EOL_UNKNOWN,
    EOL_LF,
    EOL_CR,
    EOL_CRLF
} EolType;

/*
 * This struct contains all the state variables used throughout
 * reading lines from a file, some of the fields are borrowed
 * from 5.X's CopyStateData
 */
typedef struct TextReadStateData
{
    bool		fe_eof;			/* true if detected end of copy data */
    EolType		eol_type;		/* EOL type of input */
    char	   *eol_str;		/* optional NEWLINE from command. before eol_type is defined */
    int			client_encoding;	/* remote side's character encoding */
    bool		need_transcoding;		/* client encoding diff from server? */
    FmgrInfo   *enc_conversion_proc; /* conv proc from exttbl encoding to
										server or the other way around */
    FmgrInfo   *custom_formatter_func; /* function to convert to custom format */
    uint64		processed;		/* # of tuples processed */
    char	   *escape;
    char	   *null_print;		/* NULL marker string (server encoding!) */
    int			null_print_len; /* length of same */
    char	   *null_print_client;		/* same converted to client encoding */
    char	   *delim;			/* column delimiter (must be 1 byte) */
    bool		fill_missing;	/* missing attrs at end of line are NULL */

    /* these are just for error messages, see copy_in_error_callback */
    int64	cur_lineno;		/* line number for error messages.  Negative means it isn't available. */
    const char *cur_attname;	/* current att for error messages */

    /*
     * These variables are used to reduce overhead in textual COPY FROM.
     *
     * attribute_buf holds the separated, de-escaped text for each field of
     * the current line.  The CopyReadAttributes functions return arrays of
     * pointers into this buffer.  We avoid palloc/pfree overhead by re-using
     * the buffer on each cycle.
     */
    StringInfoData attribute_buf;

    /*
     * Similarly, line_buf holds the whole input line being processed. The
     * input cycle is first to read the whole line into line_buf, convert it
     * to server encoding there, and then extract the individual attribute
     * fields into attribute_buf.  line_buf is preserved unmodified so that we
     * can display it in error messages if appropriate.
     */
    StringInfoData line_buf;

    int		   *attr_offsets;

    bool		line_buf_converted;		/* converted to server encoding? */

    char*		raw_buf;
    int			raw_buf_index;	/* next byte to process */
    bool		raw_buf_done;	/* finished processing the current buffer */
    int			missing_bytes;  /* see scanTextLine() for explanation */
    /* Greenplum Database specific variables */
    char		eol_ch[2];		/* The byte values of the 1 or 2 eol bytes */
    bool		escape_off;		/* treat backslashes as non-special? */
    bool		delimiter_off;  /* no delimiter. 1-column external tabs only */
    bool		line_done;		/* finished processing the whole line or
								 * stopped in the middle */
    bool		end_marker;
    char	   *begloc;
    char	   *endloc;
    StringInfoData executor_err_context;		/* error context text from QE */

    /* for TEXT format */
    bool		cr_in_prevbuf;	/* CR was last character of the data input
								 * buffer */

} TextReadStateData;

typedef struct {
    TupleDesc desc;
    Datum     *values;
    bool      *nulls;
    int       *attr_offsets;
    List	   *attnumlist;		/* integer list of attnums */
    FmgrInfo   *conv_functions;
    Oid        *typioparams;
    int        nColumns;
    TextReadStateData readState;
    int        line_number;
} format_text_state;

#define ISOCTAL(c) (((c) >= '0') && ((c) <= '7'))
#define OCTVALUE(c) ((c) - '0')

#endif

