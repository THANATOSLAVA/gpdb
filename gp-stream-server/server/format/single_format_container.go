package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ Container = (*SingleFormatContainer)(nil)

// SingleFormatContainer has only one Format, when only one data source is available.
// For kafka, it's key or value, without meta. For file, it's content.
type SingleFormatContainer struct {
	f       Format
	loc     int
	columns []shared.Column
}

// NewSingleFormatContainer creates SingleFormatContainer using ConfigInputOption
func NewSingleFormatContainer(source shared.SourceDataFormatter, loc int) (*SingleFormatContainer, error) {
	f, err := NewFormat(source)
	if err != nil {
		return nil, err
	}
	switch loc {
	case kafkaconfig.DataLocationKey: //Do nothing
	case kafkaconfig.DataLocationValue: //Do nothing
	default:
		return nil, errUnknownDataLocation
	}

	return &SingleFormatContainer{
		f:       f,
		loc:     loc,
		columns: source.GetColumns(),
	}, nil
}

// GetColumns returns columns of underlying format
func (sfc *SingleFormatContainer) GetColumns() []shared.Column {
	return sfc.columns
}

// GetFormat delegates GetFormat to underlying format.
func (sfc *SingleFormatContainer) GetFormat() string {
	return sfc.f.GetFormat()
}

// GetFormatFunction delegates GetFormatFunction to underlying format.
func (sfc *SingleFormatContainer) GetFormatFunction() string {
	return sfc.f.GetFormatFunction()
}

// GetFormatOption delegates GetFormatOption to underlying format.
func (sfc *SingleFormatContainer) GetFormatOption() []string {
	return sfc.f.GetFormatOption()
}

// FormatData chooses the data source and let underlying format to handle.
func (sfc *SingleFormatContainer) FormatData(fpool *FPool, key, value, _, _ []byte, info string) (data *FData, err error) {
	if sfc.loc == kafkaconfig.DataLocationKey {
		data, err = sfc.f.FormatData(fpool, key)
	} else if sfc.loc == kafkaconfig.DataLocationValue {
		data, err = sfc.f.FormatData(fpool, value)
	} else {
		// shouldn't get here.
		return nil, errUnknownDataLocation
	}
	if err == nil {
		data.info = info
		return
	}
	return nil, err
}

func (sfc *SingleFormatContainer) GetCSVDeliFormatContainer() Format {
	if sfc != nil {
		switch sfc.f.(type) {
		case *CSVAndTextFormat, *DelimitedFormat:
			return sfc.f
		default:
			return nil
		}
	}
	return nil
}
