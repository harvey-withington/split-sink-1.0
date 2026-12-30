package suggest

type kind int

const (
	other kind = iota
	image
	video
	sound
	design
)

// kinds are the files that git is bad at. SVG is left out, as it is text.
var kinds = byExtension(map[kind][]string{
	image: {
		".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".heic", ".heif", ".bmp", ".tif", ".tiff", ".tga", ".exr", ".hdr",
		".raw", ".dng", ".cr2", ".cr3", ".nef", ".arw", ".orf", ".rw2", ".raf",
	},
	video: {".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".mxf", ".mts", ".m2ts", ".wmv", ".braw", ".r3d", ".mpg", ".mpeg"},
	sound: {".wav", ".mp3", ".aac", ".flac", ".ogg", ".opus", ".m4a", ".aif", ".aiff", ".wma"},
	design: {
		".psd", ".psb", ".ai", ".indd", ".afphoto", ".afdesign", ".afpub", ".xcf", ".kra", ".procreate", ".sketch",
		".blend", ".c4d", ".fbx", ".max", ".ma", ".mb", ".abc", ".vdb", ".usdz", ".glb",
	},
})

func byExtension(lists map[kind][]string) map[string]kind {
	out := map[string]kind{}
	for k, extensions := range lists {
		for _, extension := range extensions {
			out[extension] = k
		}
	}
	return out
}

// madeAgain are the names of folders that programs fill and can fill again.
// "Nowhere" means no backup, so only names that are well known for it are here.
var madeAgain = map[string]bool{
	"node_modules": true, "bower_components": true, "__pycache__": true, ".venv": true, "venv": true,
	".pytest_cache": true, ".mypy_cache": true, ".ruff_cache": true, ".cache": true, "cache": true, "dist": true,
	".next": true, ".nuxt": true, ".svelte-kit": true, ".turbo": true, ".parcel-cache": true, ".gradle": true,
	"deriveddata": true, "media cache": true, "media cache files": true, "render cache": true, "cacheclip": true,
	"optimizedmedia": true, "proxymedia": true, "adobe premiere pro video previews": true,
	"adobe premiere pro audio previews": true,
}
