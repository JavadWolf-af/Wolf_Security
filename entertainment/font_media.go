package entertainment

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Source: entertainment/font.go
const MaxFontInputRunes = 600

func ParseFontCommand(input string) (string, bool) {
	input = strings.TrimSpace(input)
	for _, command := range []string{msgCentralized2843FD806E33525A, "font"} {
		if len(input) < len(command) || !strings.EqualFold(input[:len(command)], command) {
			continue
		}
		rest := input[len(command):]
		if rest == "" {
			return "", true
		}
		first, _ := utf8.DecodeRuneInString(rest)
		if !unicode.IsSpace(first) {
			continue
		}
		return strings.TrimSpace(rest), true
	}
	return "", false
}

func RenderFontVariants(text string) string {
	escaped := html.EscapeString(text)
	stretched := html.EscapeString(PersianStretchText(text))
	variants := []string{
		msgCentralized9C60B20BB49C7E58 + escaped,
		msgCentralized191719BD1C6E4465 + escaped + "</b>",
		msgCentralized2FE0446762B5424B + stretched,
		msgCentralized8F0160B75C594FE4 + escaped + "】",
		msgCentralized88F29B85A4102C5C + escaped + " ꧂",
		msgCentralized1929500BFDEB3615 + escaped + " ✦",
		msgCentralized8CCE54C08F3F0498 + escaped + " 』",
	}
	return strings.Join(variants, "\n\n")
}

func PersianStretchText(text string) string {
	runes := []rune(text)
	var out strings.Builder
	out.Grow(len(text) + len(runes))
	for i, current := range runes {
		out.WriteRune(current)
		if i+1 >= len(runes) || !canJoinFollowingArabicLetter(current) || !isArabicLetter(runes[i+1]) {
			continue
		}
		out.WriteRune('ـ')
	}
	return out.String()
}

func isArabicLetter(value rune) bool {
	return unicode.IsLetter(value) &&
		(value >= 0x0600 && value <= 0x06FF ||
			value >= 0x0750 && value <= 0x077F ||
			value >= 0x08A0 && value <= 0x08FF)
}

func canJoinFollowingArabicLetter(value rune) bool {
	if !isArabicLetter(value) {
		return false
	}
	return !strings.ContainsRune(msgCentralized130B8EED57899F57, value)
}

// Source: entertainment/media.go
const (
	MaxVideoStickerBytes  = 256 * 1024
	MaxStaticStickerBytes = 512 * 1024
)

func FFmpegAvailable() (string, error) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", errors.New(msgCentralized51BE431A88C3F842)
	}
	return path, nil
}

func runFFmpeg(ctx context.Context, binary string, args ...string) error {
	if binary == "" {
		var err error
		binary, err = FFmpegAvailable()
		if err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		detail := string(output)
		if len(detail) > 500 {
			detail = detail[:500]
		}
		return fmt.Errorf(msgCentralized8FA3C40CB3135E3E, detail)
	}
	return nil
}

// ConvertImageToStaticSticker creates a transparent 512px WebP sticker.
func ConvertImageToStaticSticker(ctx context.Context, binary, input, output string) error {
	if err := runFFmpeg(ctx, binary,
		"-v", "error", "-y", "-i", input, "-frames:v", "1",
		"-vf", "scale=512:512:force_original_aspect_ratio=decrease,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000,format=yuva420p",
		"-c:v", "libwebp", "-lossless", "0", "-q:v", "78", "-compression_level", "6",
		output,
	); err != nil {
		return err
	}
	return ensureFileSize(output, MaxStaticStickerBytes)
}

// ConvertVideoToVideoSticker creates a silent looping VP9 WebM sticker.
// Telegram requires a 512px side, no audio, <=3 seconds, <=30 FPS and <=256 KB.
func ConvertVideoToVideoSticker(ctx context.Context, binary, input, output string) error {
	var lastErr error
	for _, crf := range []string{"38", "42", "46", "50", "54"} {
		if err := runFFmpeg(ctx, binary,
			"-v", "error", "-y", "-i", input, "-t", "3", "-an",
			"-vf", "fps=30,scale=512:512:force_original_aspect_ratio=decrease,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=black@0.0,format=yuva420p",
			"-c:v", "libvpx-vp9", "-b:v", "0", "-crf", crf,
			"-deadline", "good", "-cpu-used", "4", "-row-mt", "1",
			"-threads", "2", "-auto-alt-ref", "0", "-loop", "0", "-an",
			output,
		); err != nil {
			lastErr = err
			continue
		}
		info, err := os.Stat(output)
		if err != nil {
			lastErr = err
			continue
		}
		if info.Size() <= MaxVideoStickerBytes {
			return nil
		}
		lastErr = fmt.Errorf(msgCentralized0027F2A46191E666, (info.Size()+1023)/1024)
	}
	if lastErr == nil {
		lastErr = errors.New(msgCentralized61FFEF9CB69CBBB2)
	}
	return lastErr
}

func ConvertStickerToPhoto(ctx context.Context, binary, input, output string) error {
	return runFFmpeg(ctx, binary, "-v", "error", "-y", "-i", input, "-frames:v", "1", output)
}

func ConvertStickerToGIF(ctx context.Context, binary, input, output string) error {
	return runFFmpeg(ctx, binary, "-v", "error", "-y", "-i", input,
		"-vf", "fps=12,scale=480:-1:flags=lanczos", "-loop", "0", output)
}

func ensureFileSize(path string, max int64) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() > max {
		return fmt.Errorf(msgCentralizedE42D60D6BC3D3B73, (info.Size()+1023)/1024)
	}
	return nil
}
