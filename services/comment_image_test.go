package services

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"probe/api/comment"
	"probe/api/comment_image_upload"
	"probe/api/commentwrite"
	"probe/apierr"
)

type fakeCommentImageClient struct {
	fakeCommentClient
	responses [][]byte
	calls     int
}

func (f *fakeCommentImageClient) RequestCloudUpload(_ context.Context, _ string, _ string, _ map[string]string, _ string, _ []byte) ([]byte, error) {
	index := f.calls
	f.calls++
	if index >= len(f.responses) {
		return nil, apierr.New(apierr.KindInternal, "unexpected extra call")
	}
	return f.responses[index], nil
}

func commentPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCommentWriteUploadImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "comment.png")
	if err := os.WriteFile(path, commentPNG(t, 24, 12), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &fakeCommentImageClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"authorization":"T"}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"x-bss-filename":"a.png","x-bss-bucket":"cmtimg"}}`),
	}}
	svc := NewCommentWrite(loggedInStore(t), c)
	result, err := svc.UploadImage(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if result.URL != "https://cmtimgbssdl.kugou.com/a.png" || result.Width != 24 || result.Height != 12 {
		t.Fatalf("result=%+v", result)
	}
	if c.calls != 2 {
		t.Fatalf("calls=%d", c.calls)
	}
}

func TestCommentWriteUploadImageUnsupportedAndReadFailure(t *testing.T) {
	svc := NewCommentWrite(loggedInStore(t), &fakeCommentClient{})
	path := filepath.Join(t.TempDir(), "x.png")
	if err := os.WriteFile(path, commentPNG(t, 2, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UploadImage(context.Background(), path); err == nil || err.(*apierr.ApiError).Kind != apierr.KindUnsupported {
		t.Fatalf("missing transport should be unsupported: %v", err)
	}
	c := &fakeCommentImageClient{}
	svc = NewCommentWrite(loggedInStore(t), c)
	if _, err := svc.UploadImage(context.Background(), filepath.Join(t.TempDir(), "missing.png")); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("missing file should be input: %v", err)
	}
}

func TestCommentWriteUploadImageRejectsOversizeBeforeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(comment_image_upload.MaxImageBytes + 1); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	c := &fakeCommentImageClient{}
	svc := NewCommentWrite(loggedInStore(t), c)
	_, uploadErr := svc.UploadImage(context.Background(), path)
	apiErr, ok := uploadErr.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("超大图片应在读入前拒绝: %v", uploadErr)
	}
	if c.calls != 0 {
		t.Fatal("超大图片不应发起上传请求")
	}
}

func TestCommentWriteSendWithImages(t *testing.T) {
	c := &fakeCommentClient{commentRaw: []byte(`{"status":1,"err_code":0}`)}
	svc := NewCommentWrite(loggedInStore(t), c)
	ack, err := svc.Send(context.Background(), comment.ResourceAlbum, "1", nil, "n", "", commentAttachment("https://cmtimgbssdl.kugou.com/a.png", 10, 20))
	if err != nil || ack == nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
}

func commentAttachment(url string, width, height uint32) (out commentwrite.Attachment) {
	out.URL = url
	out.Width = width
	out.Height = height
	out.Mark = 1
	out.Scalable = true
	return out
}
