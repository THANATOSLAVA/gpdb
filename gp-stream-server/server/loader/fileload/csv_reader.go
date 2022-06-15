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
func getDataBlockCSV(data []byte, bs int, quote byte, escape byte, newline byte, isCRLF bool, header bool) (blockEnd int) {
	if len(data) < bs && !header {
		// data is less than a block, we are at the end of file
		// if header is true, we need to skip the first line, ignore the data size
		return len(data)
	}

	blockEnd = -1

	var (
		lastByte   byte = 0
		inQuote         = false
		lastWasESC      = false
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
		} else if (!isCRLF && ch == newline) || (isCRLF && lastByte == '\r' && ch == '\n') {
			blockEnd = i + 1
			if header {
				return
			}
		} else if ch == quote {
			inQuote = true
		}
		if isCRLF {
			lastByte = ch
		}
	}

	return
}

func (fr *FileReader) getCsvOptions() (quote byte, escape byte, newline byte, isCRLF bool, header bool, err error) {
	quote, escape, newline, isCRLF, err = '"', '\\', '\n', false, nil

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
	newlinePrint := ""
	switch newlineStr {
	case "CR":
		isCRLF = false
		newline = '\r'
		newlinePrint = "CR"
	case "LF":
		isCRLF = false
		newline = '\n'
		newlinePrint = "LF"
	case "CRLF":
		isCRLF = true
		newlinePrint = "CRLF"
	case "":
		gpss.Glogger.Warnf("cannot find newline for csv file, using '\\n' for default")
		newlinePrint = "LF"
	default:
		err = fmt.Errorf("newline: '%s' is not suppoted for csv file, should be one of LF, CR, CRLF", newlineStr)
		return
	}

	header = csvOptions.Header

	gpss.Glogger.Debugf("csv options: quote:%v, escape:%v, newline:%s, header:%v", quote, escape, newlinePrint, header)
	return
}
