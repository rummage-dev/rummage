package core

// Event is an input to State.Apply: Key, Paste, Resize, DirRead,
// PreviewLoaded or WriteDone.
type Event interface {
	event()
}

// Action is a set of KeyMap bindings.
type Action uint32

// The KeyMap bindings a key press can match.
const (
	ActUp Action = 1 << iota
	ActDown
	ActPageUp
	ActPageDown
	ActHome
	ActEnd
	ActNavigate
	ActBack
	ActSelect
	ActSelectDir
	ActToggle
	ActToggleAll
	ActHidden
	ActCancel
	ActSearch
	ActNewFile
	ActNewFolder
	ActDelete
)

// EditKey is a key with a fixed meaning while typing a search or a name.
type EditKey int

// The editing keys.
const (
	EditNone EditKey = iota
	EditEscape
	EditEnter
	EditBackspace
)

// Key is a key press. Actions holds every binding it matches, since custom
// bindings may overlap and which one applies depends on the state; Edit and
// Text are used while typing a search or a name.
type Key struct {
	Actions Action
	Edit    EditKey
	Text    string
}

// Paste is bracketed-paste text.
type Paste struct {
	Text string
}

// Resize is a new terminal size.
type Resize struct {
	Width, Height int
}

// DirRead is the result of the ReadDir effect numbered Seq.
type DirRead struct {
	Dir     string
	Seq     uint64
	Entries []Entry
	Err     error
}

// PreviewLoaded is the result of a LoadPreview effect, for the entry at Path
// and the load numbered Seq. Text holds the built-in preview; Raw holds a
// custom PreviewFunc's output instead. Children is the number of entries in a
// directory whose listing Text shows.
type PreviewLoaded struct {
	Path     string
	Seq      uint64
	Text     SafeText
	Raw      RawANSI
	Children int
}

// WriteDone is the result of a Write effect. It must be applied right after
// the event that asked for the write, before any other event.
type WriteDone struct {
	Err error
	// Gone holds the paths of Write.Selected that a failed Remove deleted
	// anyway, as found by Gone.
	Gone []string
}

func (Key) event()           {}
func (Paste) event()         {}
func (Resize) event()        {}
func (DirRead) event()       {}
func (PreviewLoaded) event() {}
func (WriteDone) event()     {}

// Effects is the I/O an event asks for. At most one field is set.
type Effects struct {
	// ReadDir asks for a directory listing, delivered as a DirRead.
	ReadDir *ReadDir
	// Preview asks for a preview, delivered as a PreviewLoaded.
	Preview *LoadPreview
	// Write asks for a file to be created or removed, at once; its result is
	// applied as a WriteDone.
	Write *Write
	// Finish reports that the picker has finished; Status tells how.
	Finish bool
}

func (fx Effects) none() bool {
	return fx.ReadDir == nil && fx.Preview == nil && fx.Write == nil && !fx.Finish
}

// ReadDir describes a directory listing to load with LoadDir.
type ReadDir struct {
	Dir        string
	Seq        uint64
	ShowHidden bool
	Filters    []string
	Extensions []string
}

// LoadPreview describes a preview to build for Entry in a pane of Width by
// Height cells, with BuildPreview or a custom PreviewFunc.
type LoadPreview struct {
	Entry         Entry
	Seq           uint64
	Width, Height int
	ShowHidden    bool
}

// WriteOp is a filesystem change.
type WriteOp int

// The filesystem changes.
const (
	CreateFile WriteOp = iota
	CreateDir
	Remove
)

// Write describes a filesystem change: creating Name in Dir, or removing Path.
type Write struct {
	Op   WriteOp
	Dir  string
	Name string
	Path string
	// Selected holds the selected paths at or below Path, for Remove only.
	Selected []string
}
