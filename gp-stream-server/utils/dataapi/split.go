package dataapiutil

import (
	"bytes"
	"errors"
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"io"
	"os"
)

// Splitter struct which contains options for splitting
// FileChunkSize - a size of chunk in bytes, should be set by client (2M by default)
// SplitFormatter - data file format type, should be set by client (only support csv and delimeted text('\n') currently)
// inputFilePath - data file you want to load into server, should set by client
type Splitter struct {
	FileChunkSize  int64 //in bytes
	bufferSize     int64 //in bytes
	SplitFormatter format
	InputFilePath  string
	header         []byte        // record csv's header
	firstLine      bool          // set firstLine to true when initializing Splitter
	BulkBuffer     *bytes.Buffer // tmp buffer
	fileBuffer     *bytes.Buffer // read file for bufferSize's size each time
	resultbuf      *bytes.Buffer // each file chunk's content
	index          int64         // record each file chunk's position
	pos            int64         // set pos to 0 when intializing Splitter or to the position you want to split
	curPos         int64
}

// New initializes Splitter struct
func NewSplitter() Splitter {
	return Splitter{
		FileChunkSize: 2000000,
		firstLine:     true,
		pos:           int64(0),
	}
}

// Split splits file into smaller chunks
func (s *Splitter) Split(file *os.File) ([]byte, error) {
	s.index = 0
	// get file size
	stat, err := file.Stat()
	if err != nil {
		msg := fmt.Sprintf("Couldn't get file stat %s : %v", s.InputFilePath, err)
		return nil, errors.New(msg)
	}
	fileSize := stat.Size()

	if s.pos >= fileSize {
		return nil, nil
	}

	if fileSize-s.pos < s.FileChunkSize {
		s.bufferSize = fileSize - s.pos
	} else {
		s.bufferSize = s.FileChunkSize
	}

	bufBulk := make([]byte, s.bufferSize-int64(s.BulkBuffer.Len()))

	// Read len(bufBulk) bytes from the File starting at former position.
	size, err := file.Read(bufBulk)
	if err != nil {
		msg := fmt.Sprintf("Couldn't read file bulk %s : %v", s.InputFilePath, err)
		return nil, errors.New(msg)
	}
	s.fileBuffer = bytes.NewBuffer(make([]byte, 0, s.bufferSize))
	if s.BulkBuffer.Len() != 0 {
		s.fileBuffer.Write(s.BulkBuffer.Bytes())
		s.BulkBuffer.Reset()
	}
	s.fileBuffer.Write(bufBulk[:size])

	// Split file
	if s.SplitFormatter.FormatType == "CSV" {
		err = s.readLinesFromBulkCsv()
	} else if s.SplitFormatter.FormatType == "DELIMITED" {
		err = s.readLinesFromBulkDelimited()
	} else {
		return nil, errors.New("Not support split formatter!")
	}

	s.pos = s.index + s.pos

	if err != nil {
		return nil, err
	}
	return s.resultbuf.Bytes(), nil
}

// readLinesFromBulkCsv reads bulk line by line
func (s *Splitter) readLinesFromBulkCsv() error {
	//Just for csv header
	if s.SplitFormatter.CsvOption.Header && s.header != nil {
		s.BulkBuffer.Write(s.header)
	}

	for {
		bytesLine, err := s.readByteLine()
		if err != nil {
			return err
		}

		// record csv header
		if s.firstLine && s.SplitFormatter.CsvOption.Header {
			s.firstLine = false
			s.header = bytesLine
		}

		// reading to the end of fileBuffer, judge the buffer length.
		if s.BulkBuffer.Len()+len(bytesLine) >= int(s.FileChunkSize) || bytesLine == nil {
			s.index = s.curPos
			gpss.Glogger.Debugf("Split %d bytes into new buffer", len(s.BulkBuffer.Bytes()))
			if len(s.BulkBuffer.Bytes()) == 0 || (s.SplitFormatter.CsvOption.Header && len(s.BulkBuffer.Bytes()) == len(s.header)) {
				return errors.New("Not a complete row during the file splitting, please increase FileChunkSize.")
			}
			s.resultbuf = bytes.NewBuffer(s.BulkBuffer.Bytes())
			s.BulkBuffer.Reset()
			if s.index < int64(s.fileBuffer.Len()) {
				s.BulkBuffer.Write(s.fileBuffer.Bytes()[s.index:])
			}
			return nil
		}

		if bytesLine != nil {
			s.BulkBuffer.Write(bytesLine)
		}
	}
}

// read one csv record within quoted-fields
func (s *Splitter) readByteLine() ([]byte, error) {
	quote := s.SplitFormatter.CsvOption.Quote
	escape := s.SplitFormatter.CsvOption.Escape
	var newLine byte
	inQuote := false
	lastWasEsc := false
	var isCRLF bool
	var lastByte byte
	s.curPos = s.index
	buffer := s.fileBuffer.Bytes()

	switch s.SplitFormatter.CsvOption.Newline {
	case "CR":
		isCRLF = false
		newLine = '\r'
	case "LF":
		isCRLF = false
		newLine = '\n'
	case "CRLF":
		isCRLF = true
	default:
		gpss.Glogger.Error("Not support newline for CSV")
	}
	for i, value := range buffer[s.curPos:s.bufferSize] {
		if inQuote {
			if !lastWasEsc {
				if string(value) == quote {
					inQuote = false
				} else if string(value) == escape {
					lastWasEsc = true
				}
			} else {
				lastWasEsc = false
			}
		} else if (!isCRLF && value == newLine) ||
			isCRLF && lastByte == '\r' && value == '\n' {
			s.index = s.index + int64(i) + 1
			break
		} else if string(value) == quote {
			inQuote = true
		}
		// record the last byte, if the newline is CRLF
		if isCRLF {
			lastByte = value
		}
	}
	// Can't exceed filechunksize capacity.
	if s.index > s.FileChunkSize {
		s.index = s.curPos
		return nil, nil
	}

	// One situation to notice:
	//the last few bytes may not meet the newline symbol during the for loop.
	if s.index == s.curPos {
		return nil, nil
	}

	return buffer[s.curPos:s.index], nil
}

// readLinesFromBulkDelimited reads bulk line by line
func (s *Splitter) readLinesFromBulkDelimited() error {
	tmpBuffer := bytes.NewBuffer(s.fileBuffer.Bytes())

	for {
		bytesLine, err := s.fileBuffer.ReadBytes('\n')
		if err != nil && err == io.EOF {
			gpss.Glogger.Debugf("Split %d bytes into new buffer", len(s.BulkBuffer.Bytes()))
			if len(s.BulkBuffer.Bytes()) == 0 {
				return errors.New("Not a complete row during the file splitting, please increase FileChunkSize.")
			}
			s.resultbuf = bytes.NewBuffer(s.BulkBuffer.Bytes())
			s.BulkBuffer.Reset()
			if s.index < s.bufferSize {
				s.BulkBuffer.Write(tmpBuffer.Bytes()[s.index:])
			}
			return nil
		}
		if err != nil {
			return err
		}
		s.BulkBuffer.Write(bytesLine)
		s.index += int64(len(bytesLine))
	}
}
