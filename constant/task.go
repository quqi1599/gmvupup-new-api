package constant

type TaskPlatform string

const (
	TaskPlatformSuno            TaskPlatform = "suno"
	TaskPlatformMidjourney                   = "mj"
	TaskPlatformBackgroundRelay              = "background_relay"
	TaskPlatformTokenHub3D      TaskPlatform = "tokenhub_3d"
)

const (
	TokenHub3DBaseURL       = "https://tokenhub.tencentmaas.com"
	TokenHub3DModel         = "hy-3d-3.6"
	TokenHub3DSubmitPath    = "/v1/api/3d/submit"
	TokenHub3DQueryPath     = "/v1/api/3d/query"
	TokenHub3DResponseLimit = 1 << 20
)

const (
	SunoActionMusic  = "MUSIC"
	SunoActionLyrics = "LYRICS"

	TaskActionGenerate          = "generate"
	TaskActionTextGenerate      = "textGenerate"
	TaskActionFirstTailGenerate = "firstTailGenerate"
	TaskActionReferenceGenerate = "referenceGenerate"
	TaskActionRemix             = "remixGenerate"
)

var SunoModel2Action = map[string]string{
	"suno_music":  SunoActionMusic,
	"suno_lyrics": SunoActionLyrics,
}
