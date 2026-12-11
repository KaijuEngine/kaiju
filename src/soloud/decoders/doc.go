// Package decoders will host the 1:1 Go ports of the vendored SoLoud
// decoders (dr_wav.h → drwav.go, dr_mp3.h → drmp3.go, dr_flac.h → drflac.go,
// stb_vorbis.c → stbvorbis.go), per Phase 6 of the port plan. They take the
// soloud File interface instead of FILE*, replacing the soloud_file_hack
// stdio shim.
package decoders
