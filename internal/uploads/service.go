package uploads

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Service struct {
	client   *minio.Client
	bucket   string
	endpoint string
	useSSL   bool
}

func New(endpoint, accessKey, secretKey, bucket string, useSSL bool) (*Service, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, err
	}
	return &Service{client: client, bucket: bucket, endpoint: endpoint, useSSL: useSSL}, nil
}

func (s *Service) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{})
}

func (s *Service) PresignPut(ctx context.Context, roomCode, fileName, contentType string) (string, string, error) {
	obj := fmt.Sprintf("rooms/%s/%s/%s", roomCode, uuid.NewString(), path.Base(fileName))
	reqParams := make(url.Values)
	if contentType != "" {
		reqParams.Set("Content-Type", contentType)
	}
	u, err := s.client.PresignedPutObject(ctx, s.bucket, obj, 15*time.Minute)
	if err != nil {
		return "", "", err
	}
	scheme := "http"
	if s.useSSL {
		scheme = "https"
	}
	publicURL := fmt.Sprintf("%s://%s/%s/%s", scheme, s.endpoint, s.bucket, obj)
	return u.String(), publicURL, nil
}
