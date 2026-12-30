// Package nbt 提供 Minecraft 二进制 NBT 编解码与 gzip 文件读写。
//
// 作为共享入口供存档元数据与 servers.dat 桥接复用；只做通用标签往返，
// 业务字段解释由各领域包负责。
package nbt

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
)

// ErrInvalidNBT 表示 NBT 数据非法、损坏或含不支持的类型。
var ErrInvalidNBT = errors.New("nbt: 编解码失败")

const (
	tagEnd       byte = 0
	tagByte      byte = 1
	tagShort     byte = 2
	tagInt       byte = 3
	tagLong      byte = 4
	tagFloat     byte = 5
	tagDouble    byte = 6
	tagByteArray byte = 7
	tagString    byte = 8
	tagList      byte = 9
	tagCompound  byte = 10
	tagIntArray  byte = 11
	tagLongArray byte = 12

	maxDepth     = 64
	maxArraySize = 64 << 20
	maxListSize  = 1 << 20
)

// Decode 从 r 读取一个化合物根标签，返回其键值表。
func Decode(r io.Reader) (map[string]any, error) {
	d := &decoder{r: r}
	tag, err := d.readByte()
	if err != nil {
		return nil, err
	}
	if tag != tagCompound {
		return nil, fmt.Errorf("nbt: 根标签应为化合物，实际为 %d: %w", tag, ErrInvalidNBT)
	}
	if _, err := d.readString(); err != nil {
		return nil, err
	}
	v, err := d.payload(tagCompound)
	if err != nil {
		return nil, err
	}
	return v.(map[string]any), nil
}

// Encode 将键值表写为不带根名称的化合物 NBT 标签。
func Encode(w io.Writer, root map[string]any) error {
	e := &encoder{w: w}
	if err := e.writeByte(tagCompound); err != nil {
		return err
	}
	if err := e.writeName(""); err != nil {
		return err
	}
	return e.payload(tagCompound, root)
}

// ReadGzip 读取 gzip 压缩的 NBT 文件。
func ReadGzip(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("nbt: 打开 %s 失败: %w", path, err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("nbt: 解压 %s 失败: %w", path, ErrInvalidNBT)
	}
	defer gz.Close()
	root, err := Decode(gz)
	if err != nil {
		return nil, fmt.Errorf("nbt: 解析 %s 失败: %w", path, err)
	}
	return root, nil
}

// WriteGzip 将键值表以 gzip 压缩写入 path。
func WriteGzip(path string, root map[string]any) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("nbt: 创建 %s 失败: %w", path, err)
	}
	gz := gzip.NewWriter(f)
	if err := Encode(gz, root); err != nil {
		gz.Close()
		f.Close()
		os.Remove(path)
		return err
	}
	if err := gz.Close(); err != nil {
		f.Close()
		os.Remove(path)
		return fmt.Errorf("nbt: 完成压缩失败: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return fmt.Errorf("nbt: 关闭 %s 失败: %w", path, err)
	}
	return nil
}

type decoder struct {
	r     io.Reader
	depth int
}

func (d *decoder) readByte() (byte, error) {
	var b [1]byte
	if _, err := io.ReadFull(d.r, b[:]); err != nil {
		return 0, fmt.Errorf("nbt: 读取标签失败: %w", ErrInvalidNBT)
	}
	return b[0], nil
}

func (d *decoder) readUint16() (uint16, error) {
	var v uint16
	if err := binary.Read(d.r, binary.BigEndian, &v); err != nil {
		return 0, fmt.Errorf("nbt: 读取长度失败: %w", ErrInvalidNBT)
	}
	return v, nil
}

func (d *decoder) readInt32() (int32, error) {
	var v int32
	if err := binary.Read(d.r, binary.BigEndian, &v); err != nil {
		return 0, fmt.Errorf("nbt: 读取 int 失败: %w", ErrInvalidNBT)
	}
	return v, nil
}

func (d *decoder) readString() (string, error) {
	n, err := d.readUint16()
	if err != nil {
		return "", err
	}
	buf := make([]byte, int(n))
	if _, err := io.ReadFull(d.r, buf); err != nil {
		return "", fmt.Errorf("nbt: 读取字符串失败: %w", ErrInvalidNBT)
	}
	return string(buf), nil
}

func (d *decoder) readBytes(n int32) ([]byte, error) {
	if n < 0 || n > maxArraySize {
		return nil, fmt.Errorf("nbt: 数组长度 %d 非法: %w", n, ErrInvalidNBT)
	}
	buf := make([]byte, int(n))
	if _, err := io.ReadFull(d.r, buf); err != nil {
		return nil, fmt.Errorf("nbt: 读取字节数组失败: %w", ErrInvalidNBT)
	}
	return buf, nil
}

func (d *decoder) payload(tag byte) (any, error) {
	switch tag {
	case tagByte:
		b, err := d.readByte()
		return int8(b), err
	case tagShort:
		var v int16
		if err := binary.Read(d.r, binary.BigEndian, &v); err != nil {
			return nil, fmt.Errorf("nbt: 读取 short 失败: %w", ErrInvalidNBT)
		}
		return v, nil
	case tagInt:
		v, err := d.readInt32()
		return v, err
	case tagLong:
		var v int64
		if err := binary.Read(d.r, binary.BigEndian, &v); err != nil {
			return nil, fmt.Errorf("nbt: 读取 long 失败: %w", ErrInvalidNBT)
		}
		return v, nil
	case tagFloat:
		var v float32
		if err := binary.Read(d.r, binary.BigEndian, &v); err != nil {
			return nil, fmt.Errorf("nbt: 读取 float 失败: %w", ErrInvalidNBT)
		}
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, fmt.Errorf("nbt: 非法 float 值: %w", ErrInvalidNBT)
		}
		return v, nil
	case tagDouble:
		var v float64
		if err := binary.Read(d.r, binary.BigEndian, &v); err != nil {
			return nil, fmt.Errorf("nbt: 读取 double 失败: %w", ErrInvalidNBT)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("nbt: 非法 double 值: %w", ErrInvalidNBT)
		}
		return v, nil
	case tagByteArray:
		n, err := d.readInt32()
		if err != nil {
			return nil, err
		}
		return d.readBytes(n)
	case tagString:
		return d.readString()
	case tagList:
		elemTag, err := d.readByte()
		if err != nil {
			return nil, err
		}
		n, err := d.readInt32()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > maxListSize {
			return nil, fmt.Errorf("nbt: 列表长度 %d 非法: %w", n, ErrInvalidNBT)
		}
		if n == 0 && elemTag != tagEnd {
			return nil, fmt.Errorf("nbt: 空列表元素类型非法: %w", ErrInvalidNBT)
		}
		out := make([]any, 0, n)
		for i := int32(0); i < n; i++ {
			v, err := d.payload(elemTag)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case tagCompound:
		d.depth++
		if d.depth > maxDepth {
			return nil, fmt.Errorf("nbt: 嵌套超过 %d 层: %w", maxDepth, ErrInvalidNBT)
		}
		defer func() { d.depth-- }()
		out := make(map[string]any)
		for {
			child, err := d.readByte()
			if err != nil {
				return nil, err
			}
			if child == tagEnd {
				return out, nil
			}
			name, err := d.readString()
			if err != nil {
				return nil, err
			}
			v, err := d.payload(child)
			if err != nil {
				return nil, err
			}
			out[name] = v
		}
	case tagIntArray:
		n, err := d.readInt32()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > maxArraySize/4 {
			return nil, fmt.Errorf("nbt: int 数组长度 %d 非法: %w", n, ErrInvalidNBT)
		}
		out := make([]int32, int(n))
		for i := range out {
			v, err := d.readInt32()
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case tagLongArray:
		n, err := d.readInt32()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > maxArraySize/8 {
			return nil, fmt.Errorf("nbt: long 数组长度 %d 非法: %w", n, ErrInvalidNBT)
		}
		out := make([]int64, int(n))
		for i := range out {
			var v int64
			if err := binary.Read(d.r, binary.BigEndian, &v); err != nil {
				return nil, fmt.Errorf("nbt: 读取 long 数组失败: %w", ErrInvalidNBT)
			}
			out[i] = v
		}
		return out, nil
	default:
		return nil, fmt.Errorf("nbt: 未知标签 %d: %w", tag, ErrInvalidNBT)
	}
}

type encoder struct {
	w     io.Writer
	depth int
}

func (e *encoder) writeByte(b byte) error {
	if _, err := e.w.Write([]byte{b}); err != nil {
		return fmt.Errorf("nbt: 写入标签失败: %w", err)
	}
	return nil
}

func (e *encoder) writeUint16(v uint16) error {
	return binary.Write(e.w, binary.BigEndian, v)
}

func (e *encoder) writeInt32(v int32) error {
	return binary.Write(e.w, binary.BigEndian, v)
}

func (e *encoder) writeName(s string) error {
	if len(s) > math.MaxUint16 {
		return fmt.Errorf("nbt: 键名过长: %w", ErrInvalidNBT)
	}
	if err := e.writeUint16(uint16(len(s))); err != nil {
		return err
	}
	_, err := io.WriteString(e.w, s)
	return err
}

func tagOf(v any) (byte, error) {
	switch v.(type) {
	case int8:
		return tagByte, nil
	case int16:
		return tagShort, nil
	case int32, int:
		return tagInt, nil
	case int64:
		return tagLong, nil
	case float32:
		return tagFloat, nil
	case float64:
		return tagDouble, nil
	case []byte:
		return tagByteArray, nil
	case string:
		return tagString, nil
	case []any:
		return tagList, nil
	case map[string]any:
		return tagCompound, nil
	case []int32:
		return tagIntArray, nil
	case []int64:
		return tagLongArray, nil
	default:
		return 0, fmt.Errorf("nbt: 不支持的值类型 %T: %w", v, ErrInvalidNBT)
	}
}

func (e *encoder) payload(tag byte, v any) error {
	switch tag {
	case tagByte:
		if x, ok := v.(int8); ok {
			return e.writeByte(byte(x))
		}
	case tagShort:
		if x, ok := v.(int16); ok {
			return binary.Write(e.w, binary.BigEndian, x)
		}
	case tagInt:
		switch x := v.(type) {
		case int32:
			return e.writeInt32(x)
		case int:
			return e.writeInt32(int32(x))
		}
	case tagLong:
		if x, ok := v.(int64); ok {
			return binary.Write(e.w, binary.BigEndian, x)
		}
	case tagFloat:
		if x, ok := v.(float32); ok {
			return binary.Write(e.w, binary.BigEndian, x)
		}
	case tagDouble:
		if x, ok := v.(float64); ok {
			return binary.Write(e.w, binary.BigEndian, x)
		}
	case tagByteArray:
		if x, ok := v.([]byte); ok {
			if err := e.writeInt32(int32(len(x))); err != nil {
				return err
			}
			_, err := e.w.Write(x)
			return err
		}
	case tagString:
		if x, ok := v.(string); ok {
			if len(x) > math.MaxUint16 {
				return fmt.Errorf("nbt: 字符串过长: %w", ErrInvalidNBT)
			}
			if err := e.writeUint16(uint16(len(x))); err != nil {
				return err
			}
			_, err := io.WriteString(e.w, x)
			return err
		}
	case tagList:
		if x, ok := v.([]any); ok {
			elemTag := tagEnd
			if len(x) > 0 {
				var err error
				elemTag, err = tagOf(x[0])
				if err != nil {
					return err
				}
			}
			if err := e.writeByte(elemTag); err != nil {
				return err
			}
			if err := e.writeInt32(int32(len(x))); err != nil {
				return err
			}
			for _, item := range x {
				itemTag, err := tagOf(item)
				if err != nil {
					return err
				}
				if itemTag != elemTag {
					return fmt.Errorf("nbt: 列表元素类型不一致: %w", ErrInvalidNBT)
				}
				if err := e.payload(itemTag, item); err != nil {
					return err
				}
			}
			return nil
		}
	case tagCompound:
		if x, ok := v.(map[string]any); ok {
			e.depth++
			if e.depth > maxDepth {
				return fmt.Errorf("nbt: 嵌套超过 %d 层: %w", maxDepth, ErrInvalidNBT)
			}
			defer func() { e.depth-- }()
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				childTag, err := tagOf(x[k])
				if err != nil {
					return err
				}
				if err := e.writeByte(childTag); err != nil {
					return err
				}
				if err := e.writeName(k); err != nil {
					return err
				}
				if err := e.payload(childTag, x[k]); err != nil {
					return err
				}
			}
			return e.writeByte(tagEnd)
		}
	case tagIntArray:
		if x, ok := v.([]int32); ok {
			if err := e.writeInt32(int32(len(x))); err != nil {
				return err
			}
			var buf bytes.Buffer
			for _, item := range x {
				if err := binary.Write(&buf, binary.BigEndian, item); err != nil {
					return err
				}
			}
			_, err := e.w.Write(buf.Bytes())
			return err
		}
	case tagLongArray:
		if x, ok := v.([]int64); ok {
			if err := e.writeInt32(int32(len(x))); err != nil {
				return err
			}
			var buf bytes.Buffer
			for _, item := range x {
				if err := binary.Write(&buf, binary.BigEndian, item); err != nil {
					return err
				}
			}
			_, err := e.w.Write(buf.Bytes())
			return err
		}
	}
	return fmt.Errorf("nbt: 标签 %d 与值类型 %T 不匹配: %w", tag, v, ErrInvalidNBT)
}
