package nvidianim

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

type InputError struct{ error }

func invalid(message string) error { return &InputError{errors.New(message)} }

type upload struct {
	contentType string
	data        []byte
}

func readUpload(c *gin.Context, name string) ([]byte, string, error) {
	form, err := common.ParseMultipartFormReusable(c)
	if err != nil {
		return nil, "", invalid("multipart/form-data body required")
	}
	defer form.RemoveAll()
	files := form.File[name]
	if len(files) != 1 || files[0].Size == 0 {
		return nil, "", invalid("expected one non-empty " + name + " file")
	}
	f, err := files[0].Open()
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, "", err
	}
	var options string
	if values := form.Value["options"]; len(values) > 0 {
		options = values[0]
	}
	return data, options, nil
}

// Only the document and options parts belong on the upstream wire.
func parseDocument(c *gin.Context, test bool) (upload, error) {
	var data []byte
	var options string
	var err error
	if test {
		data = probeImage()
	} else {
		data, options, err = readUpload(c, "document")
		if err != nil {
			return upload{}, err
		}
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	typ := http.DetectContentType(data)
	ext, ok := map[string]string{"image/jpeg": "jpg", "image/png": "png"}[typ]
	if !ok {
		return upload{}, invalid("expected a single JPEG or PNG page")
	}
	part, err := w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {fmt.Sprintf(`form-data; name="document"; filename="document.%s"`, ext)}, "Content-Type": {typ}})
	if err != nil {
		return upload{}, err
	}
	if _, err = part.Write(data); err != nil {
		return upload{}, err
	}
	if options != "" {
		var fields map[string]any
		if common.UnmarshalJsonStr(options, &fields) != nil || fields == nil {
			return upload{}, invalid("options must be a JSON object")
		}
		part, err = w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="options"`}, "Content-Type": {"application/json"}})
		if err != nil {
			return upload{}, err
		}
		if _, err = io.WriteString(part, options); err != nil {
			return upload{}, err
		}
	}
	if err = w.Close(); err != nil {
		return upload{}, err
	}
	return upload{w.FormDataContentType(), buf.Bytes()}, nil
}

// Riva expects raw LINEAR_PCM. Skip padding, LIST and other optional WAV
// chunks without treating them as samples or trusting their declared length.
func wavPCM(wav []byte, hz uint32) ([]byte, error) {
	if len(wav) < 12 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return nil, invalid("expected a WAV file")
	}
	var pcm []byte
	valid := false
	le := binary.LittleEndian
	for data := wav[12:]; len(data) >= 8; {
		size := int64(le.Uint32(data[4:8]))
		if size > int64(len(data)-8) {
			return nil, invalid("truncated WAV chunk")
		}
		part := data[8 : 8+size]
		switch string(data[:4]) {
		case "fmt ":
			valid = size >= 16 && le.Uint16(part) == 1 && le.Uint16(part[2:]) == 1 && le.Uint32(part[4:]) == hz && le.Uint16(part[14:]) == 16
		case "data":
			pcm = part
		}
		data = data[8+size:]
		if size%2 != 0 && len(data) > 0 {
			data = data[1:]
		}
	}
	if !valid || len(pcm) == 0 || len(pcm)%2 != 0 {
		return nil, invalid(fmt.Sprintf("expected mono PCM16 WAV at %d Hz", hz))
	}
	return pcm, nil
}

func pcmWAV(pcm []byte, hz uint32) []byte {
	b := make([]byte, 44+len(pcm))
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], hz)
	le.PutUint32(b[28:], hz*2)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(len(pcm)))
	copy(b[44:], pcm)
	return b
}
