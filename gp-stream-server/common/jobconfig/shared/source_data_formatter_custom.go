package shared

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"

	"github.com/pivotal/gp-stream-server/utils/util"
)

var _ SourceDataFormatter = (*CustomSourceDataFormat)(nil)

type CustomSourceDataFormat struct {
	Columns []Column

	Name    string
	Options []string
	Param   string
}

// GetColumns returns Columns list
func (cf *CustomSourceDataFormat) GetColumns() []Column {
	return cf.Columns
}

func ParseCustomParamString(param string) ([]string, error) {
	param = strings.TrimSpace(param)
	options := []string{}
	if len(param) == 0 {
		// Empty param string, returns empty array, not nil
		return options, nil
	}
	phase := PhaseKey
	buf := bytes.Buffer{}
	quoteChar := 'c'
	for i, r := range param {
		switch phase {
		case PhaseKey:
			if !unicode.IsPrint(r) || r == ' ' {
				continue
			}
			if r == '"' || r == ',' {
				return nil, fmt.Errorf("unexpected %c at %v", r, i)
			}
			if r == '=' {
				if buf.Len() == 0 {
					return nil, fmt.Errorf("missing key at %v", i)
				}
				phase++
			}
			buf.WriteRune(r)
		case PhaseEqualSign:
			if r != '"' && r != '\'' {
				return nil, fmt.Errorf("expect single/double quote at %v", i)
			}
			quoteChar = r
			phase++
			buf.WriteRune(r)
		case PhaseInQuote:
			if r == quoteChar {
				phase++
			}
			buf.WriteRune(r)
		case PhaseCommaOrEscapeQuote:
			if r == quoteChar {
				// Escape quote
				phase = PhaseInQuote
				// We need to have double quote twice for SQL
				buf.WriteRune(r)
				continue
			}
			if r != ',' {
				return nil, fmt.Errorf("expect comma at %v", i)
			}
			options = append(options, buf.String())
			buf.Reset()
			phase = PhaseKey
		}
	}

	// Last part should in PhaseCommaOrEscapeQuote
	switch phase {
	case PhaseKey:
		if buf.Len() > 0 {
			return nil, fmt.Errorf("missing equal sign before eof")
		} else {
			return nil, fmt.Errorf("missing key")
		}
	case PhaseEqualSign:
		return nil, fmt.Errorf("missing value")
	case PhaseInQuote:
		return nil, fmt.Errorf("missing quote before eof")
	case PhaseCommaOrEscapeQuote:
		// success
	}
	options = append(options, buf.String())
	return options, nil
}

func NewCustomSourceDataFormat(columns []Column, name, param string) (cf *CustomSourceDataFormat, err error) {
	options, err := ParseCustomParamString(param)
	if err != nil {
		return nil, util.ErrWrap(err, "invalid parameter string for custom format")
	}

	for _, opt := range options {
		if len(opt) >= PostgresNameDataLength {
			return nil, ErrParamOptionTooLong
		}
	}

	return &CustomSourceDataFormat{
		Columns: columns,
		Name:    name,
		Options: options,
		Param:   param,
	}, nil
}
