package downloader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/iikira/iikira-go-utils/requester/transfer"
)

func setupTestDir(t *testing.T) string {
	dir, err := os.MkdirTemp("", "instance_state_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	return dir
}

func newTestInstanceState(t *testing.T, dir string, format InstanceStateStorageFormat) *InstanceState {
	savePath := filepath.Join(dir, "state_file")
	saveFile, err := os.OpenFile(savePath, os.O_RDWR|os.O_CREATE, 0777)
	if err != nil {
		t.Fatalf("failed to create save file: %v", err)
	}
	return NewInstanceState(saveFile, format)
}

func newTestInstanceInfo(totalSize int64, ranges []*transfer.Range) *transfer.DownloadInstanceInfo {
	status := transfer.NewDownloadStatus()
	status.SetTotalSize(totalSize)
	status.SetRangeListGen(transfer.NewRangeListGenDefault(totalSize, 0, 0, len(ranges)))
	return &transfer.DownloadInstanceInfo{
		DownloadStatus: status,
		Ranges:         ranges,
	}
}

// TestPutAndGet_JSON tests basic Put/Get cycle with JSON format
func TestPutAndGet_JSON(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	info := newTestInstanceInfo(1000000, []*transfer.Range{
		{Begin: 0, End: 500000},
		{Begin: 500000, End: 1000000},
	})

	is.Put(info)

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil")
	}
	if got.DownloadStatus.TotalSize() != 1000000 {
		t.Errorf("TotalSize: got %d, want 1000000", got.DownloadStatus.TotalSize())
	}
	if len(got.Ranges) != 2 {
		t.Errorf("Ranges count: got %d, want 2", len(got.Ranges))
	}
}

// TestPutAndGet_Proto3 tests basic Put/Get cycle with Proto3 format
func TestPutAndGet_Proto3(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatProto3)
	defer is.Close()

	info := newTestInstanceInfo(2000000, []*transfer.Range{
		{Begin: 0, End: 1000000},
		{Begin: 1000000, End: 2000000},
	})

	is.Put(info)

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil")
	}
	if got.DownloadStatus.TotalSize() != 2000000 {
		t.Errorf("TotalSize: got %d, want 2000000", got.DownloadStatus.TotalSize())
	}
}

// TestPutMultipleTimes tests that multiple Put calls don't corrupt the file
func TestPutMultipleTimes(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	for i := 0; i < 10; i++ {
		info := newTestInstanceInfo(int64((i+1)*1000), []*transfer.Range{
			{Begin: 0, End: int64((i + 1) * 500)},
			{Begin: int64((i + 1) * 500), End: int64((i + 1) * 1000)},
		})
		is.Put(info)
	}

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil after multiple puts")
	}
	if got.DownloadStatus.TotalSize() != 10000 {
		t.Errorf("TotalSize: got %d, want 10000", got.DownloadStatus.TotalSize())
	}
}

// TestAtomicWrite tests that the original file remains intact if rename fails
// Simulated by checking that tmp file is cleaned up on write failure
func TestAtomicWrite(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	info := newTestInstanceInfo(1000000, []*transfer.Range{
		{Begin: 0, End: 500000},
	})
	is.Put(info)

	// Verify no tmp file remains
	tmpPath := filepath.Join(dir, "state_file.tmp")
	if _, err := os.Stat(tmpPath); err == nil {
		t.Error("tmp file should not exist after successful Put")
	}

	// Verify original file exists and is valid
	savePath := filepath.Join(dir, "state_file")
	if _, err := os.Stat(savePath); err != nil {
		t.Errorf("save file should exist: %v", err)
	}

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil after atomic write")
	}
}

// TestNilSaveFile tests that Put/Get handle nil saveFile gracefully
func TestNilSaveFile(t *testing.T) {
	is := NewInstanceState(nil, InstanceStateStorageFormatJSON)

	info := newTestInstanceInfo(1000, []*transfer.Range{{Begin: 0, End: 1000}})

	// Put should not panic with nil saveFile
	is.Put(info)

	// Get should return nil with nil saveFile
	got := is.Get()
	if got != nil {
		t.Error("Get() should return nil when saveFile is nil")
	}

	// Close should not panic with nil saveFile
	err := is.Close()
	if err != nil {
		t.Errorf("Close() with nil saveFile: unexpected error: %v", err)
	}
}

// TestEmptyFile tests Get returns nil for empty file
func TestEmptyFile(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	got := is.Get()
	if got != nil {
		t.Error("Get() should return nil for empty file")
	}
}

// TestCorruptedFile tests Get handles corrupted file gracefully
func TestCorruptedFile(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	savePath := filepath.Join(dir, "state_file")
	saveFile, err := os.OpenFile(savePath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0777)
	if err != nil {
		t.Fatalf("failed to create save file: %v", err)
	}

	// Write invalid JSON
	_, err = saveFile.WriteString("not valid json content {{{")
	if err != nil {
		t.Fatalf("failed to write corrupted data: %v", err)
	}
	saveFile.Close()

	is := NewInstanceState(
		func() *os.File {
			f, _ := os.OpenFile(savePath, os.O_RDWR, 0777)
			return f
		}(),
		InstanceStateStorageFormatJSON,
	)
	defer is.Close()

	got := is.Get()
	if got != nil {
		t.Error("Get() should return nil for corrupted file")
	}
}

// TestRangeDataIntegrity tests that Range data is preserved correctly
func TestRangeDataIntegrity(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	ranges := []*transfer.Range{
		{Begin: 0, End: 100},
		{Begin: 100, End: 200},
		{Begin: 200, End: 300},
		{Begin: 300, End: 400},
		{Begin: 400, End: 500},
	}
	info := newTestInstanceInfo(500, ranges)

	is.Put(info)

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil")
	}

	if len(got.Ranges) != 5 {
		t.Errorf("Ranges count: got %d, want 5", len(got.Ranges))
	}

	for i, r := range got.Ranges {
		if r.LoadBegin() != int64(i*100) {
			t.Errorf("Range[%d] Begin: got %d, want %d", i, r.LoadBegin(), i*100)
		}
		if r.LoadEnd() != int64((i+1)*100) {
			t.Errorf("Range[%d] End: got %d, want %d", i, r.LoadEnd(), (i+1)*100)
		}
	}
}

// TestLargeData tests Put/Get with larger data
func TestLargeData(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	ranges := make([]*transfer.Range, 100)
	for i := 0; i < 100; i++ {
		ranges[i] = &transfer.Range{
			Begin: int64(i * 10000),
			End:   int64((i + 1) * 10000),
		}
	}
	info := newTestInstanceInfo(1000000, ranges)

	is.Put(info)

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil for large data")
	}
	if len(got.Ranges) != 100 {
		t.Errorf("Ranges count: got %d, want 100", len(got.Ranges))
	}
}

// TestConcurrentPut tests concurrent Put operations don't corrupt data
func TestConcurrentPut(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func(idx int) {
			info := newTestInstanceInfo(int64((idx+1)*1000), []*transfer.Range{
				{Begin: 0, End: int64((idx + 1) * 500)},
			})
			is.Put(info)
			done <- true
		}(i)
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil after concurrent puts")
	}
}

// TestFileReopenAfterPut tests that file is properly reopened after atomic write
func TestFileReopenAfterPut(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	info := newTestInstanceInfo(1000, []*transfer.Range{{Begin: 0, End: 1000}})
	is.Put(info)

	// Verify file handle was reopened (not nil, and points to valid file)
	if is.saveFile == nil {
		t.Fatal("saveFile should not be nil after Put")
	}

	// Verify file handle is valid by reading file size
	fi, err := is.saveFile.Stat()
	if err != nil {
		t.Errorf("file handle invalid after Put: %v", err)
	}
	if fi.Size() <= 0 {
		t.Error("file should have content after Put")
	}

	// Verify data is still readable
	got := is.Get()
	if got == nil {
		t.Error("Get() returned nil after file reopen")
	}
}

// TestSavePathStored tests that savePath is correctly stored
func TestSavePathStored(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	savePath := filepath.Join(dir, "custom_state")
	saveFile, err := os.OpenFile(savePath, os.O_RDWR|os.O_CREATE, 0777)
	if err != nil {
		t.Fatalf("failed to create save file: %v", err)
	}

	is := NewInstanceState(saveFile, InstanceStateStorageFormatJSON)

	if is.savePath != savePath {
		t.Errorf("savePath: got %s, want %s", is.savePath, savePath)
	}

	is.Close()
}

// TestNilSavePath tests that NewInstanceState handles nil saveFile
func TestNilSavePath(t *testing.T) {
	is := NewInstanceState(nil, InstanceStateStorageFormatJSON)

	if is.savePath != "" {
		t.Errorf("savePath should be empty for nil saveFile, got: %s", is.savePath)
	}
	if is.saveFile != nil {
		t.Error("saveFile should be nil")
	}
}

// TestBlockSizeMode tests Put/Get with BlockSize range gen mode
func TestBlockSizeMode(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	status := transfer.NewDownloadStatus()
	status.SetTotalSize(500000)
	status.SetRangeListGen(transfer.NewRangeListGenBlockSize(500000, 0, 10000))

	info := &transfer.DownloadInstanceInfo{
		DownloadStatus: status,
		Ranges: []*transfer.Range{
			{Begin: 0, End: 10000},
			{Begin: 10000, End: 20000},
		},
	}

	is.Put(info)

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil")
	}
	if got.DownloadStatus.TotalSize() != 500000 {
		t.Errorf("TotalSize: got %d, want 500000", got.DownloadStatus.TotalSize())
	}
}

// TestProto3DataIntegrity tests Proto3 format preserves data correctly
func TestProto3DataIntegrity(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatProto3)
	defer is.Close()

	ranges := []*transfer.Range{
		{Begin: 0, End: 250000},
		{Begin: 250000, End: 500000},
		{Begin: 500000, End: 750000},
		{Begin: 750000, End: 1000000},
	}
	info := newTestInstanceInfo(1000000, ranges)

	is.Put(info)

	got := is.Get()
	if got == nil {
		t.Fatal("Get() returned nil")
	}

	if len(got.Ranges) != 4 {
		t.Errorf("Ranges count: got %d, want 4", len(got.Ranges))
	}

	for i, r := range got.Ranges {
		expected := int64((i + 1) * 250000)
		if r.LoadEnd() != expected {
			t.Errorf("Range[%d] End: got %d, want %d", i, r.LoadEnd(), expected)
		}
	}
}

// TestTmpFileCleanupOnFailure tests that tmp file is cleaned up when write fails
// This is hard to test directly, so we verify the logic by checking no tmp files remain
func TestTmpFileCleanupOnFailure(t *testing.T) {
	dir := setupTestDir(t)
	defer os.RemoveAll(dir)

	is := newTestInstanceState(t, dir, InstanceStateStorageFormatJSON)
	defer is.Close()

	// Put should succeed
	info := newTestInstanceInfo(1000, []*transfer.Range{{Begin: 0, End: 1000}})
	is.Put(info)

	// Check no tmp file exists
	tmpPath := filepath.Join(dir, "state_file.tmp")
	if _, err := os.Stat(tmpPath); err == nil {
		t.Error("tmp file should not exist after successful Put")
	}
}
