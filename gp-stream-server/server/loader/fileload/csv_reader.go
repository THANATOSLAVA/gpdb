package fileload

import (
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/format"
)

const (
	BlockSize = 1024 * 1024
)

// getDataBlock get the index of the end of last line in this block
// return -1 if this block doesn't include a complete line
func getDataBlockCSV(data []byte, bs int, quote byte, escape byte, newline string, header bool) (blockEnd int) {
	dataLen := len(data)
	if dataLen < bs && !header {
		// data is less than a block, we are at the end of file
		// if header is true, we need to skip the first line, ignore the data size
		return len(data)
	}
	eolLen := len(newline)
	blockEnd = -1

	var (
		inQuote    = false
		lastWasESC = false
	)

	for i, ch := range data {
		if inQuote {
			if !lastWasESC {
				if ch == quote {
					inQuote = false
				} else if ch == escape {
					lastWasESC = true
				}
			} else {
				lastWasESC = false
			}
		} else if i+eolLen <= dataLen && string(data[i:i+eolLen]) == newline {
			blockEnd = i + eolLen
			if header {
				return
			}
		} else if ch == quote {
			inQuote = true
		}
	}

	return
}

func (fr *FileReader) getCsvOptions() (quote byte, escape byte, newline string, header bool, err error) {
	quote, escape, newline, err = '"', '\\', "\n", nil

	formatContainer, _ := fr.formatter.(*format.SingleFormatContainer)
	format := formatContainer.GetCSVDeliFormatContainer().(*format.CSVAndTextFormat)
	csvOptions := format.GetCsvOptions()

	quoteStr := csvOptions.Quote
	if len(quoteStr) == 1 {
		quote = quoteStr[0]
	} else if quoteStr == "" {
		gpss.Glogger.Warnf("cannot find quote for csv file, using '\"' for default")
	} else {
		err = fmt.Errorf("quote must be single ASCII character, '%s' is not suppoted for csv file", quoteStr)
		return
	}

	escapeStr := csvOptions.Escape
	if len(escapeStr) == 1 {
		escape = escapeStr[0]
	} else if escapeStr == "" {
		gpss.Glogger.Warnf("cannot find escape for csv file, using '\\' for default")
	} else {
		err = fmt.Errorf("escape must be single ASCII character, '%s' is not suppoted for csv file", escapeStr)
		return
	}

	newlineStr := csvOptions.NewLine
	switch newlineStr {
	case "CR":
		newline = "\r"
	case "LF":
		// do nothing, default is "\n"
		break
	case "CRLF":
		newline = "\r\n"
	case "":
		gpss.Glogger.Warnf("cannot find newline for csv file, using '\\n' for default")
	default:
		err = fmt.Errorf("newline: '%s' is not suppoted for csv file, should be one of LF, CR, CRLF", newlineStr)
		return
	}

	header = csvOptions.Header

	gpss.Glogger.Debugf("csv options: quote:%v, escape:%v, newline:%s, header:%v", quote, escape, newline, header)
	return
}
