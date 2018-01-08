#ifndef GPFMT_PROTOBUF_H
#define GPFMT_PROTOBUF_H
extern "C"
{
#include <c.h>
}
namespace api {
typedef enum {
    SUCCESS,
    PARSE_FAIL,
    COLUMN_MISMATCH,
    UNPACK_FAIL,
    UNKNOWN_TYPE
} UnpackStatus;

extern UnpackStatus UnpackData(void* ctx, int nColumns, void* data, int length);

extern void FillBoolValue(void* ctx, int index, bool v);
extern void FillInt32Value(void* ctx, int index, int32 v);
extern void FillInt64Value(void* ctx, int index, int64 v);
extern void FillUInt32Value(void* ctx, int index, uint32 v);
extern void FillUInt64Value(void* ctx, int index, uint64 v);
extern void FillFloatValue(void* ctx, int index, float v);
extern void FillDoubleValue(void* ctx, int index, double v);
extern void FillStringValue(void* ctx, int index, const char* str, size_t len);
extern void FillBytesValue(void* ctx, int index, const void* data, size_t len);
extern void FillTimestampValue(void* ctx, int index, int64 second, int32 nano);
extern void FillNullValue(void* ctx, int index);
extern void FillOtherValue(void* ctx, int index, const void* buf, size_t len);
}
#endif
