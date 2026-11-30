// ABOUTME: The camera side of a card pull: take the 0x9206, dial the FTP in it, upload a clip, report with 0x1206.
// ABOUTME: Without it the SD-card half of a platform is a button with nothing behind it — the file is what makes the flow real.
package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/terminal"
)

// fromCard answers a card pull. It returns false because the terminal loop sends the
// general acknowledgement, which is all a real camera answers this message with: the
// upload itself takes minutes and reports separately.
func fromCard(dev *terminal.Client, msg *jt808.Message) bool {
	var order ftpOrder
	if err := order.decode(msg.Body); err != nil {
		log.Printf("card pull: %v", err)
		return false
	}
	log.Printf("card pull: channel %d, %s stream, to ftp://%s:%d%s",
		order.Channel, map[byte]string{1: "main", 2: "sub"}[order.Stream], order.Host, order.Port, order.Path)

	go func() {
		clip, err := makeClip(order)
		if err != nil {
			log.Printf("card pull: %v", err)
			uploadDone(dev, msg.Header.Serial, 1) // 1: the camera could not send it
			return
		}
		if err := upload(order, clip); err != nil {
			log.Printf("card pull upload: %v", err)
			uploadDone(dev, msg.Header.Serial, 1)
			return
		}
		log.Printf("card pull: %d bytes uploaded", len(clip))
		uploadDone(dev, msg.Header.Serial, 0)
	}()
	return false
}

func uploadDone(dev *terminal.Client, serial uint16, result byte) {
	done := jt808.FTPUploadDone{Serial: serial, Result: result}
	if _, err := dev.Send(jt808.MsgFTPUploadDone, done.AppendBody(nil)); err != nil {
		log.Printf("card pull: reporting the upload: %v", err)
	}
}

// makeClip is the recording the camera would have had. It is a real MP4 rather than
// filler, because the point of the exercise is a clip that plays on the screen.
func makeClip(order ftpOrder) ([]byte, error) {
	seconds := int(order.To.Sub(order.From).Seconds())
	if seconds < 1 || seconds > 60 {
		seconds = 10
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("fake-card-%d.mp4", time.Now().UnixNano()))
	defer os.Remove(path)

	// testsrc2 counts frames on screen, which is enough to see that this is the window
	// that was asked for; drawtext needs a build of ffmpeg half the world does not have.
	size := "704x576"
	if order.Stream == 2 {
		size = "352x288" // the sub stream is the light one, and it has to look like it
	}
	cmd := exec.Command(*ffmpegPath,
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=%s:rate=15:duration=%d", size, seconds),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
		"-movflags", "+faststart", "-y", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return os.ReadFile(path)
}

// ftpOrder is the 0x9206 as a camera reads it. The library writes this message and never
// reads it, so the reading is here.
type ftpOrder struct {
	Host     string
	Port     uint16
	User     string
	Password string
	Path     string
	Channel  byte
	From, To time.Time
	Stream   byte
}

func (o *ftpOrder) decode(body []byte) error {
	read := func() (string, error) {
		if len(body) < 1 {
			return "", fmt.Errorf("short body")
		}
		n := int(body[0])
		if len(body) < 1+n {
			return "", fmt.Errorf("short string")
		}
		s := string(body[1 : 1+n])
		body = body[1+n:]
		return s, nil
	}
	var err error
	if o.Host, err = read(); err != nil {
		return err
	}
	if len(body) < 2 {
		return fmt.Errorf("no port")
	}
	o.Port = uint16(body[0])<<8 | uint16(body[1])
	body = body[2:]
	if o.User, err = read(); err != nil {
		return err
	}
	if o.Password, err = read(); err != nil {
		return err
	}
	if o.Path, err = read(); err != nil {
		return err
	}
	// channel, from, to, alarm, media, stream, storage, when
	if len(body) < 1+6+6+8+4 {
		return fmt.Errorf("short tail")
	}
	o.Channel = body[0]
	o.From, o.To = bcdTime(body[1:7]), bcdTime(body[7:13])
	o.Stream = body[1+6+6+8+1]
	return nil
}

// bcdTime reads the six BCD bytes a window is written in. The clock is the device's own,
// which here is this machine's.
func bcdTime(b []byte) time.Time {
	n := func(v byte) int { return int(v>>4)*10 + int(v&0x0f) }
	return time.Date(2000+n(b[0]), time.Month(n(b[1])), n(b[2]), n(b[3]), n(b[4]), n(b[5]), 0, time.Local)
}

// upload is the camera's FTP client: log in, change into the directory it was given —
// which is the platform's request id — and send the file over a passive connection.
func upload(order ftpOrder, data []byte) error {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(order.Host, strconv.Itoa(int(order.Port))), 10*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	r := bufio.NewReader(conn)

	line := func() (string, error) {
		for {
			s, err := r.ReadString('\n')
			if err != nil {
				return "", err
			}
			s = strings.TrimRight(s, "\r\n")
			if len(s) > 3 && s[3] == '-' || strings.HasPrefix(s, " ") {
				continue
			}
			return s, nil
		}
	}
	say := func(format string, args ...any) (string, error) {
		if _, err := fmt.Fprintf(conn, format+"\r\n", args...); err != nil {
			return "", err
		}
		return line()
	}

	if _, err := line(); err != nil {
		return err
	}
	if _, err := say("USER %s", order.User); err != nil {
		return err
	}
	if answer, err := say("PASS %s", order.Password); err != nil || !strings.HasPrefix(answer, "230") {
		return fmt.Errorf("login: %v %q", err, answer)
	}
	if _, err := say("TYPE I"); err != nil {
		return err
	}
	if _, err := say("MKD %s", order.Path); err != nil {
		return err
	}
	if answer, err := say("CWD %s", order.Path); err != nil || !strings.HasPrefix(answer, "250") {
		return fmt.Errorf("cwd: %v %q", err, answer)
	}

	answer, err := say("PASV")
	if err != nil {
		return err
	}
	open, closing := strings.Index(answer, "("), strings.Index(answer, ")")
	if open < 0 || closing < 0 {
		return fmt.Errorf("no address in %q", answer)
	}
	parts := strings.Split(answer[open+1:closing], ",")
	if len(parts) != 6 {
		return fmt.Errorf("odd address %q", answer)
	}
	nums := make([]int, 6)
	for i, p := range parts {
		if nums[i], err = strconv.Atoi(strings.TrimSpace(p)); err != nil {
			return err
		}
	}
	dataConn, err := net.Dial("tcp", fmt.Sprintf("%d.%d.%d.%d:%d", nums[0], nums[1], nums[2], nums[3], nums[4]<<8|nums[5]))
	if err != nil {
		return err
	}

	// The name a BSJ camera writes: ident, channel, alarm, stream, and the window.
	name := fmt.Sprintf("%s_%d_1_0_%s.mp4", sim, order.Channel, order.From.Format("20060102150405"))
	if answer, err = say("STOR %s", name); err != nil || !strings.HasPrefix(answer, "150") {
		_ = dataConn.Close()
		return fmt.Errorf("stor: %v %q", err, answer)
	}
	if _, err := dataConn.Write(data); err != nil {
		_ = dataConn.Close()
		return err
	}
	_ = dataConn.Close()
	if answer, err = line(); err != nil || !strings.HasPrefix(answer, "226") {
		return fmt.Errorf("after the file: %v %q", err, answer)
	}
	_, _ = say("QUIT")
	return nil
}
