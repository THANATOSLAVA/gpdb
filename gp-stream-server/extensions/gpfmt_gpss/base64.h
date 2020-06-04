#ifndef GPFMT_BASE64_H
#define GPFMT_BASE64_H
unsigned base64_enc_len(const char *src, unsigned srclen);
unsigned base64_encode(const char *src, unsigned len, char *dst);
#endif
