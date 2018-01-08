#include <string>
#include <google/protobuf/timestamp.pb.h>

#include "data.pb.h"
#include "gpfmt_protobuf.h"

using namespace google::protobuf;

namespace api{

UnpackStatus
UnpackData(void* ctx, int nColumns, void* data, int len)
{
    Row rd;
    if (!rd.ParseFromArray(data, len))
        return PARSE_FAIL;

    if (rd.columns_size() != nColumns)
        return COLUMN_MISMATCH;

    for (int i = 0; i < nColumns; i++)
    {
        const DBValue& value = rd.columns(i);

        switch (value.DBType_case())
        {
        case DBValue::kInt32Value:
            FillInt32Value(ctx, i, value.int32value());
            break;
        case DBValue::kInt64Value:
            FillInt64Value(ctx, i, value.int64value());
            break;
        case DBValue::kUint32Value:
            FillUInt32Value(ctx, i, value.uint32value());
            break;
        case DBValue::kUint64Value:
            FillUInt64Value(ctx, i, value.uint64value());
            break;
        case DBValue::kFloat32Value:
            FillFloatValue(ctx, i, value.float32value());
            break;
        case DBValue::kFloat64Value:
            FillDoubleValue(ctx, i, value.float64value());
            break;
        case DBValue::kStringValue:
            FillStringValue(ctx, i, value.stringvalue().c_str(), value.stringvalue().size());
            break;
        case DBValue::kBytesValue:
            FillBytesValue(ctx, i, value.bytesvalue().c_str(), value.bytesvalue().size());
            break;
        case DBValue::kBoolValue:
            FillBoolValue(ctx, i, value.boolvalue());
            break;
        case DBValue::kTimeStampValue:
            FillTimestampValue(ctx, i, value.timestampvalue().seconds(), value.timestampvalue().nanos());
            break;
        case DBValue::kNullValue:
            FillNullValue(ctx, i);
            break;
        case DBValue::kOtherValue:
            FillOtherValue(ctx, i, value.othervalue().c_str(), value.othervalue().size());
            break;
        default:
            return UNKNOWN_TYPE;
        }
    }
    return SUCCESS;
}

}
