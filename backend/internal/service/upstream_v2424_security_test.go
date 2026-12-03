package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type v2424AvatarRepo struct {
	UserRepository
	writes int
}

func (r *v2424AvatarRepo) UpsertUserAvatar(context.Context, int64, UpsertUserAvatarInput) (*UserAvatar, error) {
	r.writes++
	return &UserAvatar{}, nil
}

func TestV2424AvatarValidatesCompleteImageBeforeStorage(t *testing.T) {
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	valid := append([]byte(nil), encoded.Bytes()...)
	dataURL := func(mime string, data []byte) string {
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	for _, tc := range []struct {
		name, input string
		want        error
	}{
		{"corrupt-small-png", dataURL("image/png", valid[:33]), ErrAvatarInvalid},
		{"not-an-image", dataURL("image/png", []byte("small-avatar")), ErrAvatarInvalid},
		{"svg", dataURL("image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)), ErrAvatarNotImage},
		{"mime-mismatch", dataURL("image/jpeg", valid), ErrAvatarNotImage},
		{"encoded-size-before-decode", "data:image/png;base64," + strings.Repeat("!", base64.StdEncoding.EncodedLen(maxInlineAvatarBytes)+1), ErrAvatarTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &v2424AvatarRepo{}
			svc := NewUserService(repo, nil, nil, nil)
			_, err := svc.SetAvatar(t.Context(), 7, tc.input)
			require.ErrorIs(t, err, tc.want)
			require.Zero(t, repo.writes, "invalid image never reaches persistence")
		})
	}
	for _, dimensions := range [][2]uint32{{25000, 25000}, {4097, 1}, {4001, 4000}} {
		bomb := append([]byte(nil), valid...)
		binary.BigEndian.PutUint32(bomb[16:20], dimensions[0])
		binary.BigEndian.PutUint32(bomb[20:24], dimensions[1])
		binary.BigEndian.PutUint32(bomb[29:33], crc32.ChecksumIEEE(bomb[12:29]))
		_, err := normalizeInlineUserAvatarInput(dataURL("image/png", bomb))
		require.ErrorIs(t, err, ErrAvatarDimensionsTooLarge, "reject dimensions before full decode")
	}
	avatar, err := normalizeInlineUserAvatarInput("data: IMAGE/PNG ;BASE64,\n" + base64.StdEncoding.EncodeToString(valid))
	require.NoError(t, err)
	require.Equal(t, dataURL("image/png", valid), avatar.URL)
	require.Equal(t, len(valid), avatar.ByteSize)
	encoded.Reset()
	require.NoError(t, jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil))
	avatar, err = normalizeInlineUserAvatarInput(dataURL("image/jpeg", encoded.Bytes()))
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", avatar.ContentType)
}

func TestV2424BedrockRejectsRegionInjectionAcrossBuilders(t *testing.T) {
	svc := &GatewayService{}
	for _, region := range []string{"us-east-1@127.0.0.1", "us-east-1/path", "us-east-1?x=", "us-east-1#", "us-east-1:443", "US-EAST-1", strings.Repeat("a", 33)} {
		account := &Account{Credentials: map[string]any{"aws_region": region, "aws_access_key_id": "test-id", "aws_secret_access_key": "test-secret"}}
		_, err := NewBedrockSignerFromAccount(account)
		require.Error(t, err)
		_, err = resolveBedrockRuntimeRegion(account)
		require.Error(t, err)
		require.Empty(t, BuildBedrockURL(region, "model", false))
		for _, stream := range []bool{false, true} {
			_, err = svc.buildUpstreamRequestBedrockAPIKey(t.Context(), []byte(`{}`), "model", region, stream, "test-key")
			require.Error(t, err)
			_, err = svc.buildUpstreamRequestBedrock(t.Context(), []byte(`{}`), "model", region, stream, NewBedrockSigner("id", "secret", "", "us-east-1"))
			require.Error(t, err)
		}
	}
	for _, region := range []string{"", " us-east-1 ", "eu-west-1", "us-gov-west-1", "us-iso-east-1", "ap-southeast-2"} {
		target, err := BuildBedrockURLSafe(region, "us.anthropic.claude-opus:0", true)
		require.NoError(t, err)
		require.Contains(t, target, ".amazonaws.com/model/us.anthropic.claude-opus%3A0/invoke-with-response-stream")
	}
}
