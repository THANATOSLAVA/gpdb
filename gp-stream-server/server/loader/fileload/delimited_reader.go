package fileload

import (
	"bytes"
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/format"
)

func getDataBlockDeli(data []byte, bs int, eol []byte, escape byte) (blockEnd int) {
	dataEnd := len(data)
	if dataEnd < bs {
		// data is less than a block, we are at the end of file
		return dataEnd
	}

	for dataEnd > 0 {
		idx := bytes.LastIndex(data[:dataEnd], eol)
		if idx == -1 {
			return -1
		}
		blockEnd = idx + len(eol)
		// check if this eol is escaped
		count := 0
		for idx > 0 && data[idx-1] == escape {
			count++
			idx--
		}

		if count%2 == 0 {
			// this eol is true
			return
		} else if count > 0 {
			// this eol is escaped
			dataEnd = idx
		} else {
			// no esc before eol, this eol is true
			return
		}
	}

	if dataEnd == 0 {
		return -1
	}
	return
}

func (fr *FileReader) getDeliOptions() (quote byte, escape byte, eol []byte, err error) {
	quote, escape = byte(0), byte(0)

	formatContainer, _ := fr.formatter.(*format.SingleFormatContainer)
	tmpFormat := formatContainer.GetCSVDeliFormatContainer()
	if tmpFormat == nil {
		return
	}
	deliFormat := tmpFormat.(*format.DelimitedFormat)

	deliOptions := deliFormat.GetDeliOptions()

	if len(deliOptions.EolPrefix) > 16 {
		err = fmt.Errorf("eol:%s is longer than 16 bytes, not supported now", deliOptions.EolPrefix)
		return
	} else {
		eol = []byte(deliOptions.EolPrefix)
		eol = append(eol, '\n')
	}

	if len(deliOptions.QuoteStr) == 1 {
		quote = deliOptions.QuoteStr[0]
	} else if deliOptions.QuoteStr == "" {
		gpss.Glogger.Info("cannot find quote for delimited file, assume all columns are not quoted")
	} else {
		err = fmt.Errorf("quote must be single ASCII character, '%s' is not suppoted for delimited file", deliOptions.QuoteStr)
		return
	}

	if len(deliOptions.EscapeStr) == 1 {
		escape = deliOptions.EscapeStr[0]
	} else if deliOptions.EscapeStr == "" {
		gpss.Glogger.Warnf("cannot find escape for delimited file, using '\\' for default")
	} else {
		err = fmt.Errorf("escape must be single ASCII character, '%s' is not suppoted for delimited file", deliOptions.EscapeStr)
		return
	}

	gpss.Glogger.Debugf("delimited options: quote:%v, escape:%v, eol_prefix:%s", quote, escape, eol)

	return
}
