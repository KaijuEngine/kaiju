package decoders

// stbvorbis_api.go — the public API surface of the stb_vorbis port: the
// pushdata API, the data-pulling API (page finding, seeking, stream length,
// open_memory/open_file, get_frame_float) and the integer-conversion helpers.
// See stbvorbis.go for the port's deviation list.

import (
	"math"
)

// ---------------------------------------------------------------------------
// PUSHDATA API
// ---------------------------------------------------------------------------

// StbVorbisFlushPushdata mirrors stb_vorbis_flush_pushdata.
func StbVorbisFlushPushdata(f *StbVorbis) {
	f.previous_length = 0
	f.page_crc_tests = 0
	f.discard_samples_deferred = 0
	f.current_loc_valid = false
	f.first_decode = false
	f.samples_output = 0
	f.channel_buffer_start = 0
	f.channel_buffer_end = 0
}

// vorbis_search_for_page_pushdata mirrors the C vorbis_search_for_page_pushdata.
func vorbis_search_for_page_pushdata(f *StbVorbis, data []byte, data_len int) int {
	i := 0
	for i = 0; i < f.page_crc_tests; i++ {
		f.scan[i].bytes_done = 0
	}

	// if we have room for more scans, search for them first, because
	// they may cause us to stop early if their header is incomplete
	if f.page_crc_tests < STB_VORBIS_PUSHDATA_CRC_COUNT {
		if data_len < 4 {
			return 0
		}
		data_len -= 3 // need to look for 4-byte sequence, so don't miss
		// one that straddles a boundary
		for i = 0; i < data_len; i++ {
			if data[i] == 0x4f {
				if data[i+1] == ogg_page_header[1] && data[i+2] == ogg_page_header[2] && data[i+3] == ogg_page_header[3] {
					var j, length int
					var crc uint32
					// make sure we have the whole page header
					if i+26 >= data_len || i+27+int(data[i+26]) >= data_len {
						// only read up to this page start, so hopefully we'll
						// have the whole page header start next time
						data_len = i
						break
					}
					// ok, we have it all; compute the length of the page
					length = 27 + int(data[i+26])
					for j = 0; j < int(data[i+26]); j++ {
						length += int(data[i+27+j])
					}
					// scan everything up to the embedded crc (which we must 0)
					crc = 0
					for j = 0; j < 22; j++ {
						crc = crc32_update(crc, data[i+j])
					}
					// now process 4 0-bytes
					for ; j < 26; j++ {
						crc = crc32_update(crc, 0)
					}
					// len is the total number of bytes we need to scan
					n := f.page_crc_tests
					f.page_crc_tests++
					f.scan[n].bytes_left = length - j
					f.scan[n].crc_so_far = crc
					f.scan[n].goal_crc = uint32(data[i+22]) + uint32(data[i+23])<<8 + uint32(data[i+24])<<16 + uint32(data[i+25])<<24
					// if the last frame on a page is continued to the next, then
					// we can't recover the sample_loc immediately
					if data[i+27+int(data[i+26])-1] == 255 {
						f.scan[n].sample_loc = ^uint32(0)
					} else {
						f.scan[n].sample_loc = uint32(data[i+6]) + uint32(data[i+7])<<8 + uint32(data[i+8])<<16 + uint32(data[i+9])<<24
					}
					f.scan[n].bytes_done = i + j
					if f.page_crc_tests == STB_VORBIS_PUSHDATA_CRC_COUNT {
						break
					}
					// keep going if we still have room for more
				}
			}
		}
	}

	for i = 0; i < f.page_crc_tests; {
		var crc uint32
		var j int
		n := f.scan[i].bytes_done
		m := f.scan[i].bytes_left
		if m > data_len-n {
			m = data_len - n
		}
		// m is the bytes to scan in the current chunk
		crc = f.scan[i].crc_so_far
		for j = 0; j < m; j++ {
			crc = crc32_update(crc, data[n+j])
		}
		f.scan[i].bytes_left -= m
		f.scan[i].crc_so_far = crc
		if f.scan[i].bytes_left == 0 {
			// does it match?
			if f.scan[i].crc_so_far == f.scan[i].goal_crc {
				// Houston, we have page
				data_len = n + m                     // consumption amount is wherever that scan ended
				f.page_crc_tests = -1                // drop out of page scan mode
				f.previous_length = 0                // decode-but-don't-output one frame
				f.next_seg = -1                      // start a new page
				f.current_loc = f.scan[i].sample_loc // set the current sample location
				// to the amount we'd have decoded had we decoded this page
				f.current_loc_valid = f.current_loc != ^uint32(0)
				return data_len
			}
			// delete entry
			f.scan[i] = f.scan[f.page_crc_tests-1]
			f.page_crc_tests--
		} else {
			i++
		}
	}

	return data_len
}

// StbVorbisDecodeFramePushdata mirrors stb_vorbis_decode_frame_pushdata.
// Return value: number of bytes used from data.
func StbVorbisDecodeFramePushdata(
	f *StbVorbis, // the file we're decoding
	data []byte, // the memory available for decoding
	channels *int, // place to write number of float * buffers
	output *[][]float32, // place to write float ** array of float * buffers
	samples *int, // place to write number of output samples
) int {
	var i int
	var length, right, left int

	if !f.push_mode {
		return stbError(f, VORBIS_invalid_api_mixing)
	}

	if f.page_crc_tests >= 0 {
		*samples = 0
		return vorbis_search_for_page_pushdata(f, data, len(data))
	}

	f.streamBuf = data
	f.stream = 0
	f.stream_end = len(data)
	f.error = VORBIS__no_error

	// check that we have the entire packet in memory
	if is_whole_packet_present(f) == 0 {
		*samples = 0
		return 0
	}

	if vorbis_decode_packet(f, &length, &left, &right) == 0 {
		// save the actual error we encountered
		err := f.error
		if err == VORBIS_bad_packet_type {
			// flush and resynch
			f.error = VORBIS__no_error
			for get8_packet(f) != EOP {
				if f.eof {
					break
				}
			}
			*samples = 0
			return f.stream
		}
		if err == VORBIS_continued_packet_flag_invalid {
			if f.previous_length == 0 {
				// we may be resynching, in which case it's ok to hit one
				// of these; just discard the packet
				f.error = VORBIS__no_error
				for get8_packet(f) != EOP {
					if f.eof {
						break
					}
				}
				*samples = 0
				return f.stream
			}
		}
		// if we get an error while parsing, what to do?
		// well, it DEFINITELY won't work to continue from where we are!
		StbVorbisFlushPushdata(f)
		// restore the error that actually made us bail
		f.error = err
		*samples = 0
		return 1
	}

	// success!
	length = vorbis_finish_frame(f, length, left, right)
	for i = 0; i < f.channels; i++ {
		f.outputs[i] = f.channel_buffers[i][left:]
	}

	if channels != nil {
		*channels = f.channels
	}
	*samples = length
	if output != nil {
		*output = f.outputs[:f.channels]
	}
	return f.stream
}

// StbVorbisOpenPushdata mirrors stb_vorbis_open_pushdata. (The C's stack-p
// then *f = p dance collapses into using the single heap struct; the C's
// failure path leaks the decoder — moot under GC.)
func StbVorbisOpenPushdata(
	data []byte, // the memory available for decoding
	data_used *int, // only defined if result is not NULL
	error_ *int,
) *StbVorbis {
	f := &StbVorbis{}
	vorbis_init(f)
	f.streamBuf = data
	f.stream = 0
	f.stream_end = len(data)
	f.push_mode = true
	if start_decoder(f) == 0 {
		if f.eof {
			*error_ = int(VORBIS_need_more_data)
		} else {
			*error_ = int(f.error)
		}
		return nil
	}
	setup_malloc(f, stbSizeofStbVorbis) // vorbis_alloc: setup_malloc(sizeof(*p))
	if data_used != nil {
		*data_used = f.stream
	}
	*error_ = 0
	return f
}

// StbVorbisGetFileOffset mirrors stb_vorbis_get_file_offset.
func StbVorbisGetFileOffset(f *StbVorbis) uint32 {
	if f.push_mode {
		return 0
	}
	if f.streamBuf != nil {
		return uint32(f.stream - f.stream_start)
	}
	return f.f.Pos() - f.f_start
}

// ---------------------------------------------------------------------------
// DATA-PULLING API
// ---------------------------------------------------------------------------

// vorbis_find_page mirrors the C vorbis_find_page.
func vorbis_find_page(f *StbVorbis, end *uint32, last *uint32) uint32 {
	for {
		var n int
		if f.eof {
			return 0
		}
		n = int(get8(f))
		if n == 0x4f { // page header candidate
			retry_loc := StbVorbisGetFileOffset(f)
			i := 0
			// check if we're off the end of a file_section stream
			if retry_loc-25 > f.stream_len {
				return 0
			}
			// check the rest of the header
			for i = 1; i < 4; i++ {
				if get8(f) != ogg_page_header[i] {
					break
				}
			}
			if f.eof {
				return 0
			}
			if i == 4 {
				var header [27]byte
				var crc, goal, length uint32
				for i = 0; i < 4; i++ {
					header[i] = ogg_page_header[i]
				}
				for ; i < 27; i++ {
					header[i] = get8(f)
				}
				if f.eof {
					return 0
				}
				if header[4] == 0 {
					goal = uint32(header[22]) + uint32(header[23])<<8 + uint32(header[24])<<16 + uint32(header[25])<<24
					for i = 22; i < 26; i++ {
						header[i] = 0
					}
					crc = 0
					for i = 0; i < 27; i++ {
						crc = crc32_update(crc, header[i])
					}
					length = 0
					for i = 0; i < int(header[26]); i++ {
						s := get8(f)
						crc = crc32_update(crc, s)
						length += uint32(s)
					}
					if length != 0 && f.eof {
						return 0
					}
					for i = 0; i < int(length); i++ {
						crc = crc32_update(crc, get8(f))
					}
					// finished parsing probable page
					if crc == goal {
						// (the C notes it could now check that it's either got
						// the last page flag set OR it's followed by the
						// capture pattern, but doesn't)
						if end != nil {
							*end = StbVorbisGetFileOffset(f)
						}
						if last != nil {
							if header[5]&0x04 != 0 {
								*last = 1
							} else {
								*last = 0
							}
						}
						set_file_offset(f, retry_loc-1)
						return 1
					}
				}
			}
			// invalid: not a valid page, so rewind and look for next one
			set_file_offset(f, retry_loc)
		}
	}
}

// get_seek_page_info mirrors the C get_seek_page_info.
func get_seek_page_info(f *StbVorbis, z *ProbedPage) int {
	var header [27]byte
	var lacing [255]byte

	// record where the page starts
	z.page_start = StbVorbisGetFileOffset(f)

	// parse the header
	getn(f, header[:], 27)
	if header[0] != 'O' || header[1] != 'g' || header[2] != 'g' || header[3] != 'S' {
		return 0
	}
	getn(f, lacing[:], int(header[26]))

	// determine the length of the payload
	length := 0
	for i := 0; i < int(header[26]); i++ {
		length += int(lacing[i])
	}

	// this implies where the page ends
	z.page_end = z.page_start + 27 + uint32(header[26]) + uint32(length)

	// read the last-decoded sample out of the data
	z.last_decoded_sample = uint32(header[6]) + uint32(header[7])<<8 + uint32(header[8])<<16 + uint32(header[9])<<24

	// restore file state to where we were
	set_file_offset(f, z.page_start)
	return 1
}

// go_to_page_before mirrors the C go_to_page_before (rarely used function to
// seek back to the preceding page while finding the start of a packet).
func go_to_page_before(f *StbVorbis, limit_offset uint32) int {
	var previous_safe, end uint32

	// now we want to seek back 64K from the limit
	if limit_offset >= 65536 && limit_offset-65536 >= f.first_audio_page_offset {
		previous_safe = limit_offset - 65536
	} else {
		previous_safe = f.first_audio_page_offset
	}

	set_file_offset(f, previous_safe)

	for vorbis_find_page(f, &end, nil) != 0 {
		if end >= limit_offset && StbVorbisGetFileOffset(f) < limit_offset {
			return 1
		}
		set_file_offset(f, end)
	}

	return 0
}

// seek_to_sample_coarse mirrors the C seek_to_sample_coarse. The C's
// `goto error` sites return -1 from the body; the wrapper performs the
// error-label dance (seek_start + VORBIS_seek_failed). Direct returns keep
// their own codes.
func seek_to_sample_coarse(f *StbVorbis, sample_number uint32) int {
	res := seek_to_sample_coarse_body(f, sample_number)
	if res == -1 {
		// error:
		// try to restore the file to a valid state
		StbVorbisSeekStart(f)
		return stbError(f, VORBIS_seek_failed)
	}
	return res
}

// seek_to_sample_coarse_body is the body of seek_to_sample_coarse: 1 success,
// 0 plain failure, -1 = the C's `goto error`.
func seek_to_sample_coarse_body(f *StbVorbis, sample_number uint32) int {
	var left, right, mid ProbedPage
	var i, start_seg_with_known_loc, end_pos, page_start int
	var delta, stream_length, padding, last_sample_limit uint32
	var offset, bytes_per_sample float64
	probe := 0

	// find the last page and validate the target sample
	stream_length = StbVorbisStreamLengthInSamples(f)
	if stream_length == 0 {
		return stbError(f, VORBIS_seek_without_length)
	}
	if sample_number > stream_length {
		return stbError(f, VORBIS_seek_invalid)
	}

	// this is the maximum difference between the window-center (which is the
	// actual granule position value), and the right-start (which the spec
	// indicates should be the granule position (give or take one)).
	padding = uint32((f.blocksize_1 - f.blocksize_0) >> 2)
	if sample_number < padding {
		last_sample_limit = 0
	} else {
		last_sample_limit = sample_number - padding
	}

	left = f.p_first
	for left.last_decoded_sample == ^uint32(0) {
		// (untested) the first page does not have a 'last_decoded_sample'
		set_file_offset(f, left.page_end)
		if get_seek_page_info(f, &left) == 0 {
			return -1
		}
	}

	right = f.p_last
	// assert(right.last_decoded_sample != ~0U)

	// starting from the start is handled differently
	if last_sample_limit <= left.last_decoded_sample {
		if StbVorbisSeekStart(f) != 0 {
			if f.current_loc > sample_number {
				return stbError(f, VORBIS_seek_failed)
			}
			return 1
		}
		return 0
	}

	for left.page_end != right.page_start {
		// assert(left.page_end < right.page_start)
		// search range in bytes
		delta = right.page_start - left.page_end
		if delta <= 65536 {
			// there's only 64K left to search - handle it linearly
			set_file_offset(f, left.page_end)
		} else {
			if probe < 2 {
				if probe == 0 {
					// first probe (interpolate)
					data_bytes := float64(uint32(right.page_end - left.page_start))
					bytes_per_sample = data_bytes / float64(right.last_decoded_sample)
					offset = float64(left.page_start) + bytes_per_sample*float64(last_sample_limit-left.last_decoded_sample)
				} else {
					// second probe (try to bound the other side)
					err := (float64(last_sample_limit) - float64(mid.last_decoded_sample)) * bytes_per_sample
					if err >= 0 && err < 8000 {
						err = 8000
					}
					if err < 0 && err > -8000 {
						err = -8000
					}
					offset += err * 2
				}

				// ensure the offset is valid
				if offset < float64(left.page_end) {
					offset = float64(left.page_end)
				}
				if offset > float64(right.page_start-65536) {
					offset = float64(right.page_start - 65536)
				}

				set_file_offset(f, uint32(offset))
			} else {
				// binary search for large ranges (offset by 32K to ensure
				// we don't hit the right page)
				set_file_offset(f, left.page_end+(delta/2)-32768)
			}

			if vorbis_find_page(f, nil, nil) == 0 {
				return -1
			}
		}

		for {
			if get_seek_page_info(f, &mid) == 0 {
				return -1
			}
			if mid.last_decoded_sample != ^uint32(0) {
				break
			}
			// (untested) no frames end on this page
			set_file_offset(f, mid.page_end)
			// assert(mid.page_start < right.page_start)
		}

		// if we've just found the last page again then we're in a tricky file,
		// and we're close enough (if it wasn't an interpolation probe).
		if mid.page_start == right.page_start {
			if probe >= 2 || delta <= 65536 {
				break
			}
		} else {
			if last_sample_limit < mid.last_decoded_sample {
				right = mid
			} else {
				left = mid
			}
		}

		probe++
	}

	// seek back to start of the last packet
	page_start = int(left.page_start)
	set_file_offset(f, uint32(page_start))
	if start_page(f) == 0 {
		return stbError(f, VORBIS_seek_failed)
	}
	end_pos = f.end_seg_with_known_loc
	// assert(end_pos >= 0)

	for {
		for i = end_pos; i > 0; i-- {
			if f.segments[i-1] != 255 {
				break
			}
		}

		start_seg_with_known_loc = i

		if start_seg_with_known_loc > 0 || f.page_flag&PAGEFLAG_continued_packet == 0 {
			break
		}

		// (untested) the final packet begins on an earlier page
		if go_to_page_before(f, uint32(page_start)) == 0 {
			return -1
		}

		page_start = int(StbVorbisGetFileOffset(f))
		if start_page(f) == 0 {
			return -1
		}
		end_pos = f.segment_count - 1
	}

	// prepare to start decoding
	f.current_loc_valid = false
	f.last_seg = false
	f.valid_bits = 0
	f.packet_bytes = 0
	f.bytes_in_seg = 0
	f.previous_length = 0
	f.next_seg = start_seg_with_known_loc

	for i = 0; i < start_seg_with_known_loc; i++ {
		skip(f, int(f.segments[i]))
	}

	// start decoding (optimizable - this frame is generally discarded)
	if vorbis_pump_first_frame(f) == 0 {
		return 0
	}
	if f.current_loc > sample_number {
		return stbError(f, VORBIS_seek_failed)
	}
	return 1
}

// peek_decode_initial mirrors the C peek_decode_initial (the same as
// vorbis_decode_initial, but without advancing).
func peek_decode_initial(f *StbVorbis, p_left_start *int, p_left_end *int, p_right_start *int, p_right_end *int, mode *int) int {
	var bits_read, bytes_read int

	if vorbis_decode_initial(f, p_left_start, p_left_end, p_right_start, p_right_end, mode) == 0 {
		return 0
	}

	// either 1 or 2 bytes were read, figure out which so we can rewind
	bits_read = 1 + ilog(f.mode_count-1)
	if f.mode_config[*mode].blockflag != 0 {
		bits_read += 2
	}
	bytes_read = (bits_read + 7) / 8

	f.bytes_in_seg += uint8(bytes_read)
	f.packet_bytes -= bytes_read
	skip(f, -bytes_read)
	if f.next_seg == -1 {
		f.next_seg = f.segment_count - 1
	} else {
		f.next_seg--
	}
	f.valid_bits = 0

	return 1
}

// StbVorbisSeekFrame mirrors stb_vorbis_seek_frame.
func StbVorbisSeekFrame(f *StbVorbis, sample_number uint32) int {
	var max_frame_samples uint32

	if f.push_mode {
		return stbError(f, VORBIS_invalid_api_mixing)
	}

	// fast page-level search
	if seek_to_sample_coarse(f, sample_number) == 0 {
		return 0
	}

	// assert(f->current_loc_valid)
	// assert(f->current_loc <= sample_number)

	// linear search for the relevant packet
	max_frame_samples = uint32((f.blocksize_1*3 - f.blocksize_0) >> 2)
	for f.current_loc < sample_number {
		var left_start, left_end, right_start, right_end, mode, frame_samples int
		if peek_decode_initial(f, &left_start, &left_end, &right_start, &right_end, &mode) == 0 {
			return stbError(f, VORBIS_seek_failed)
		}
		// calculate the number of samples returned by the next frame
		frame_samples = right_start - left_start
		if f.current_loc+uint32(frame_samples) > sample_number {
			return 1 // the next frame will contain the sample
		} else if f.current_loc+uint32(frame_samples)+max_frame_samples > sample_number {
			// there's a chance the frame after this could contain the sample
			vorbis_pump_first_frame(f)
		} else {
			// this frame is too early to be relevant
			f.current_loc += uint32(frame_samples)
			f.previous_length = 0
			maybe_start_packet(f)
			flush_packet(f)
		}
	}
	// the next frame should start with the sample
	if f.current_loc != sample_number {
		return stbError(f, VORBIS_seek_failed)
	}
	return 1
}

// StbVorbisSeek mirrors stb_vorbis_seek.
func StbVorbisSeek(f *StbVorbis, sample_number uint32) int {
	if StbVorbisSeekFrame(f, sample_number) == 0 {
		return 0
	}

	if sample_number != f.current_loc {
		var n int
		frame_start := f.current_loc
		StbVorbisGetFrameFloat(f, &n, nil)
		// assert(sample_number > frame_start)
		// assert(f->channel_buffer_start + (int)(sample_number-frame_start) <= f->channel_buffer_end)
		f.channel_buffer_start += int(sample_number - frame_start)
	}

	return 1
}

// StbVorbisSeekStart mirrors stb_vorbis_seek_start (equivalent to
// stb_vorbis_seek(f,0)).
func StbVorbisSeekStart(f *StbVorbis) int {
	if f.push_mode {
		return stbError(f, VORBIS_invalid_api_mixing)
	}
	set_file_offset(f, f.first_audio_page_offset)
	f.previous_length = 0
	f.first_decode = true
	f.next_seg = -1
	return vorbis_pump_first_frame(f)
}

// StbVorbisStreamLengthInSamples mirrors stb_vorbis_stream_length_in_samples.
func StbVorbisStreamLengthInSamples(f *StbVorbis) uint32 {
	var restore_offset, previous_safe uint32
	var end, last_page_loc uint32

	if f.push_mode {
		return uint32(stbError(f, VORBIS_invalid_api_mixing))
	}
	if f.total_samples == 0 {
		var last uint32
		var lo, hi uint32
		var header [6]byte

		// first, store the current decode position so we can restore it
		restore_offset = StbVorbisGetFileOffset(f)

		// now we want to seek back 64K from the end (the last page must
		// be at most a little less than 64K, but let's allow a little slop)
		if f.stream_len >= 65536 && f.stream_len-65536 >= f.first_audio_page_offset {
			previous_safe = f.stream_len - 65536
		} else {
			previous_safe = f.first_audio_page_offset
		}

		set_file_offset(f, previous_safe)
		// previous_safe is now our candidate 'earliest known place that seeking
		// to will lead to the final page'

		failed := false
		if vorbis_find_page(f, &end, &last) == 0 {
			// if we can't find a page, we're hosed!
			f.error = VORBIS_cant_find_last_page
			f.total_samples = 0xffffffff
			failed = true
		}

		if !failed {
			// check if there are more pages
			last_page_loc = StbVorbisGetFileOffset(f)

			// stop when the last_page flag is set, not when we reach eof;
			// this allows us to stop short of a 'file_section' end without
			// explicitly checking the length of the section
			for last == 0 {
				set_file_offset(f, end)
				if vorbis_find_page(f, &end, &last) == 0 {
					// the last page we found didn't have the 'last page' flag
					// set. whoops!
					break
				}
				previous_safe = last_page_loc + 1
				last_page_loc = StbVorbisGetFileOffset(f)
			}

			set_file_offset(f, last_page_loc)

			// parse the header
			getn(f, header[:], 6)
			// extract the absolute granule position
			lo = get32(f)
			hi = get32(f)
			if lo == 0xffffffff && hi == 0xffffffff {
				f.error = VORBIS_cant_find_last_page
				f.total_samples = SAMPLE_unknown
			} else {
				if hi != 0 {
					lo = 0xfffffffe // saturate
				}
				f.total_samples = lo

				f.p_last.page_start = last_page_loc
				f.p_last.page_end = end
				f.p_last.last_decoded_sample = lo
			}
		}

		// done:
		set_file_offset(f, restore_offset)
	}
	if f.total_samples == SAMPLE_unknown {
		return 0
	}
	return f.total_samples
}

// StbVorbisStreamLengthInSeconds mirrors stb_vorbis_stream_length_in_seconds.
func StbVorbisStreamLengthInSeconds(f *StbVorbis) float32 {
	return float32(StbVorbisStreamLengthInSamples(f)) / float32(f.sample_rate)
}

// StbVorbisGetFrameFloat mirrors stb_vorbis_get_frame_float. *output receives
// a view of f.outputs (one []float32 per channel, resliced at `left`), the
// Go rendering of the C's float** into channel_buffers.
func StbVorbisGetFrameFloat(f *StbVorbis, channels *int, output *[][]float32) int {
	var length, right, left, i int
	if f.push_mode {
		return stbError(f, VORBIS_invalid_api_mixing)
	}

	if vorbis_decode_packet(f, &length, &left, &right) == 0 {
		f.channel_buffer_start = 0
		f.channel_buffer_end = 0
		return 0
	}

	length = vorbis_finish_frame(f, length, left, right)
	for i = 0; i < f.channels; i++ {
		f.outputs[i] = f.channel_buffers[i][left:]
	}

	f.channel_buffer_start = left
	f.channel_buffer_end = left + length

	if channels != nil {
		*channels = f.channels
	}
	if output != nil {
		*output = f.outputs[:f.channels]
	}
	return length
}

// ---------------------------------------------------------------------------
// Open functions (the stdio section's FILE* becomes the File interface)
// ---------------------------------------------------------------------------

// StbVorbisOpenFileSection mirrors stb_vorbis_open_file_section.
func StbVorbisOpenFileSection(file File, close_on_free bool, error_ *int, length uint32) *StbVorbis {
	var f *StbVorbis
	p := &StbVorbis{}
	vorbis_init(p)
	p.f = file
	p.f_start = file.Pos()
	p.stream_len = length
	p.close_on_free = close_on_free
	if start_decoder(p) != 0 {
		setup_malloc(p, stbSizeofStbVorbis) // vorbis_alloc: setup_malloc(sizeof(*p))
		f = p                               // vorbis_alloc + *f = p
		vorbis_pump_first_frame(f)
		return f
	}
	if error_ != nil {
		*error_ = int(p.error)
	}
	vorbis_deinit(p)
	return nil
}

// StbVorbisOpenFile mirrors stb_vorbis_open_file. The C computes the length
// via fseek(END)/ftell; under the filehack SEEK_END is Length()+idx.
func StbVorbisOpenFile(file File, close_on_free bool, error_ *int) *StbVorbis {
	var length, start uint32
	start = file.Pos()
	file.Seek(int(file.Length())) // filehack fseek(file, 0, SEEK_END)
	length = file.Pos() - start   // (unsigned)(ftell(file) - start)
	file.Seek(int(start))
	return StbVorbisOpenFileSection(file, close_on_free, error_, length)
}

// StbVorbisOpenMemory mirrors stb_vorbis_open_memory (the alloc_buffer
// parameter is dropped with the pool).
func StbVorbisOpenMemory(data []byte, error_ *int) *StbVorbis {
	var f *StbVorbis
	if data == nil {
		return nil
	}
	p := &StbVorbis{}
	vorbis_init(p)
	p.streamBuf = data
	p.stream = 0
	p.stream_end = len(data)
	p.stream_start = 0
	p.stream_len = uint32(len(data))
	p.push_mode = false
	if start_decoder(p) != 0 {
		setup_malloc(p, stbSizeofStbVorbis) // vorbis_alloc: setup_malloc(sizeof(*p))
		f = p                               // vorbis_alloc + *f = p
		vorbis_pump_first_frame(f)
		if error_ != nil {
			*error_ = int(VORBIS__no_error)
		}
		return f
	}
	if error_ != nil {
		*error_ = int(p.error)
	}
	vorbis_deinit(p)
	return nil
}

// ---------------------------------------------------------------------------
// Integer conversion (STB_VORBIS_NO_INTEGER_CONVERSION is not defined)
// ---------------------------------------------------------------------------

const PLAYBACK_MONO = 1
const PLAYBACK_LEFT = 2
const PLAYBACK_RIGHT = 4

// channel_position mirrors the C table built from
// L = PLAYBACK_LEFT|PLAYBACK_MONO (3), C = PLAYBACK_LEFT|PLAYBACK_RIGHT|
// PLAYBACK_MONO (7), R = PLAYBACK_RIGHT|PLAYBACK_MONO (5).
var channel_position = [7][6]int8{
	{0},
	{7},
	{3, 5},
	{3, 7, 5},
	{3, 5, 3, 5},
	{3, 7, 5, 3, 5},
	{3, 7, 5, 3, 5, 7},
}

// stbFastScaledMagic is MAGIC(15) = 1.5f*(1<<8) + 0.5f/(1<<15). The float32
// sum rounds to exactly 384.0f (384 + 2^-16 is the exact halfway point
// between 384 and 384+2^-15; round-half-even keeps the even mantissa).
const stbFastScaledMagic = float32(1.5*(1<<8) + 0.5/(1<<15))

// stbFastScaledAddend is ADDEND(15) = ((150-15) << 23) + (1 << 22).
const stbFastScaledAddend = int((150-15)<<23 + 1<<22)

// fastScaledFloatToInt is FAST_SCALED_FLOAT_TO_INT(temp, x, 15) with the
// default fast path (STB_VORBIS_NO_FAST_SCALED_FLOAT undefined): the C adds
// the magic constant in float and reads the bit pattern as a 32-bit int.
func fastScaledFloatToInt(x float32) int {
	temp := x + stbFastScaledMagic
	return int(int32(math.Float32bits(temp))) - stbFastScaledAddend
}

// clampToShort applies the C's `if ((unsigned int)(v + 32768) > 65535)` clamp.
func clampToShort(v int) int {
	if uint32(v+32768) > 65535 {
		if v < 0 {
			return -32768
		}
		return 32767
	}
	return v
}

// copy_samples mirrors the C copy_samples.
func copy_samples(dest []int16, src []float32, length int) {
	for i := 0; i < length; i++ {
		v := clampToShort(fastScaledFloatToInt(src[i]))
		dest[i] = int16(v)
	}
}

// compute_samples mirrors the C compute_samples. Note the C's `n` is declared
// outside the chunk loop and only shrinks (it never needs to grow back since
// o advances by BUFFER_SIZE); kept verbatim.
func compute_samples(mask int, output []int16, num_c int, data [][]float32, d_offset int, length int) {
	const BUFFER_SIZE = 32
	var buffer [BUFFER_SIZE]float32
	n := BUFFER_SIZE
	for o := 0; o < length; o += BUFFER_SIZE {
		for i := range buffer {
			buffer[i] = 0
		}
		if o+n > length {
			n = length - o
		}
		for j := 0; j < num_c; j++ {
			if int(channel_position[num_c][j])&mask != 0 {
				for i := 0; i < n; i++ {
					buffer[i] += data[j][d_offset+o+i]
				}
			}
		}
		for i := 0; i < n; i++ {
			v := clampToShort(fastScaledFloatToInt(buffer[i]))
			output[o+i] = int16(v)
		}
	}
}

// compute_stereo_samples mirrors the C compute_stereo_samples (same `n`
// quirk as compute_samples).
func compute_stereo_samples(output []int16, num_c int, data [][]float32, d_offset int, length int) {
	const BUFFER_SIZE = 32
	var buffer [BUFFER_SIZE]float32
	n := BUFFER_SIZE >> 1
	// o is the offset in the source data
	for o := 0; o < length; o += BUFFER_SIZE >> 1 {
		// o2 is the offset in the output data
		o2 := o << 1
		for i := range buffer {
			buffer[i] = 0
		}
		if o+n > length {
			n = length - o
		}
		for j := 0; j < num_c; j++ {
			m := int(channel_position[num_c][j]) & (PLAYBACK_LEFT | PLAYBACK_RIGHT)
			if m == (PLAYBACK_LEFT | PLAYBACK_RIGHT) {
				for i := 0; i < n; i++ {
					buffer[i*2+0] += data[j][d_offset+o+i]
					buffer[i*2+1] += data[j][d_offset+o+i]
				}
			} else if m == PLAYBACK_LEFT {
				for i := 0; i < n; i++ {
					buffer[i*2+0] += data[j][d_offset+o+i]
				}
			} else if m == PLAYBACK_RIGHT {
				for i := 0; i < n; i++ {
					buffer[i*2+1] += data[j][d_offset+o+i]
				}
			}
		}
		for i := 0; i < n<<1; i++ {
			v := clampToShort(fastScaledFloatToInt(buffer[i]))
			output[o2+i] = int16(v)
		}
	}
}

// convert_samples_short mirrors the C convert_samples_short.
func convert_samples_short(buf_c int, buffer [][]int16, b_offset int, data_c int, data [][]float32, d_offset int, samples int) {
	if buf_c != data_c && buf_c <= 2 && data_c <= 6 {
		var channel_selector = [3][2]int{{0}, {PLAYBACK_MONO}, {PLAYBACK_LEFT, PLAYBACK_RIGHT}}
		for i := 0; i < buf_c; i++ {
			compute_samples(channel_selector[buf_c][i], buffer[i][b_offset:], data_c, data, d_offset, samples)
		}
	} else {
		limit := buf_c
		if data_c < buf_c {
			limit = data_c
		}
		i := 0
		for ; i < limit; i++ {
			copy_samples(buffer[i][b_offset:], data[i][d_offset:], samples)
		}
		for ; i < buf_c; i++ {
			for j := 0; j < samples; j++ {
				buffer[i][b_offset+j] = 0
			}
		}
	}
}

// StbVorbisGetFrameShort mirrors stb_vorbis_get_frame_short.
func StbVorbisGetFrameShort(f *StbVorbis, num_c int, buffer [][]int16, num_samples int) int {
	var output [][]float32
	length := StbVorbisGetFrameFloat(f, nil, &output)
	if length > num_samples {
		length = num_samples
	}
	if length != 0 {
		convert_samples_short(num_c, buffer, 0, f.channels, output, 0, length)
	}
	return length
}

// convert_channels_short_interleaved mirrors the C
// convert_channels_short_interleaved. The C's coercion branch calls
// compute_stereo_samples buf_c times on the SAME interleaved buffer
// (idempotent); kept 1:1.
func convert_channels_short_interleaved(buf_c int, buffer []int16, data_c int, data [][]float32, d_offset int, length int) {
	if buf_c != data_c && buf_c <= 2 && data_c <= 6 {
		// assert(buf_c == 2)
		for i := 0; i < buf_c; i++ {
			compute_stereo_samples(buffer, data_c, data, d_offset, length)
		}
	} else {
		limit := buf_c
		if data_c < buf_c {
			limit = data_c
		}
		bi := 0
		for j := 0; j < length; j++ {
			i := 0
			for ; i < limit; i++ {
				fv := data[i][d_offset+j]
				v := clampToShort(fastScaledFloatToInt(fv))
				buffer[bi] = int16(v)
				bi++
			}
			for ; i < buf_c; i++ {
				buffer[bi] = 0
				bi++
			}
		}
	}
}

// StbVorbisGetFrameShortInterleaved mirrors
// stb_vorbis_get_frame_short_interleaved.
func StbVorbisGetFrameShortInterleaved(f *StbVorbis, num_c int, buffer []int16, num_shorts int) int {
	if num_c == 1 {
		return StbVorbisGetFrameShort(f, num_c, [][]int16{buffer}, num_shorts)
	}
	var output [][]float32
	length := StbVorbisGetFrameFloat(f, nil, &output)
	if length != 0 {
		if length*num_c > num_shorts {
			length = num_shorts / num_c
		}
		convert_channels_short_interleaved(num_c, buffer, f.channels, output, 0, length)
	}
	return length
}

// StbVorbisGetSamplesShortInterleaved mirrors
// stb_vorbis_get_samples_short_interleaved.
func StbVorbisGetSamplesShortInterleaved(f *StbVorbis, channels int, buffer []int16, num_shorts int) int {
	var outputs [][]float32
	length := num_shorts / channels
	n := 0
	z := f.channels
	if z > channels {
		z = channels
	}
	for n < length {
		k := f.channel_buffer_end - f.channel_buffer_start
		if n+k >= length {
			k = length - n
		}
		if k != 0 {
			convert_channels_short_interleaved(channels, buffer, f.channels, f.channel_buffers[:], f.channel_buffer_start, k)
		}
		buffer = buffer[k*channels:]
		n += k
		f.channel_buffer_start += k
		if n == length {
			break
		}
		if StbVorbisGetFrameFloat(f, nil, &outputs) == 0 {
			break
		}
	}
	return n
}

// StbVorbisGetSamplesShort mirrors stb_vorbis_get_samples_short.
func StbVorbisGetSamplesShort(f *StbVorbis, channels int, buffer [][]int16, length int) int {
	var outputs [][]float32
	n := 0
	z := f.channels
	if z > channels {
		z = channels
	}
	for n < length {
		k := f.channel_buffer_end - f.channel_buffer_start
		if n+k >= length {
			k = length - n
		}
		if k != 0 {
			convert_samples_short(channels, buffer, n, f.channels, f.channel_buffers[:], f.channel_buffer_start, k)
		}
		n += k
		f.channel_buffer_start += k
		if n == length {
			break
		}
		if StbVorbisGetFrameFloat(f, nil, &outputs) == 0 {
			break
		}
	}
	return n
}

// StbVorbisDecodeMemory mirrors stb_vorbis_decode_memory (the realloc growth
// becomes a copy-and-double with the same `total *= 2` schedule).
func StbVorbisDecodeMemory(mem []byte, channels *int, sample_rate *int, output *[]int16) int {
	data_len, offset, total, limit := 0, 0, 0, 0
	var data []int16
	v := StbVorbisOpenMemory(mem, nil)
	if v == nil {
		return -1
	}
	limit = v.channels * 4096
	*channels = v.channels
	if sample_rate != nil {
		*sample_rate = int(v.sample_rate)
	}
	offset = 0
	data_len = 0
	total = limit
	data = make([]int16, total)
	for {
		n := StbVorbisGetFrameShortInterleaved(v, v.channels, data[offset:], total-offset)
		if n == 0 {
			break
		}
		data_len += n
		offset += n * v.channels
		if offset+limit > total {
			total *= 2
			data2 := make([]int16, total)
			copy(data2, data)
			data = data2
		}
	}
	*output = data
	StbVorbisClose(v)
	return data_len
}

// StbVorbisGetSamplesFloatInterleaved mirrors
// stb_vorbis_get_samples_float_interleaved.
func StbVorbisGetSamplesFloatInterleaved(f *StbVorbis, channels int, buffer []float32, num_floats int) int {
	var outputs [][]float32
	length := num_floats / channels
	n := 0
	z := f.channels
	if z > channels {
		z = channels
	}
	for n < length {
		k := f.channel_buffer_end - f.channel_buffer_start
		if n+k >= length {
			k = length - n
		}
		bi := 0
		for j := 0; j < k; j++ {
			i := 0
			for ; i < z; i++ {
				buffer[bi] = f.channel_buffers[i][f.channel_buffer_start+j]
				bi++
			}
			for ; i < channels; i++ {
				buffer[bi] = 0
				bi++
			}
		}
		n += k
		f.channel_buffer_start += k
		if n == length {
			break
		}
		if StbVorbisGetFrameFloat(f, nil, &outputs) == 0 {
			break
		}
	}
	return n
}

// StbVorbisGetSamplesFloat mirrors stb_vorbis_get_samples_float.
func StbVorbisGetSamplesFloat(f *StbVorbis, channels int, buffer [][]float32, num_samples int) int {
	var outputs [][]float32
	n := 0
	z := f.channels
	if z > channels {
		z = channels
	}
	for n < num_samples {
		k := f.channel_buffer_end - f.channel_buffer_start
		if n+k >= num_samples {
			k = num_samples - n
		}
		if k != 0 {
			for i := 0; i < z; i++ {
				copy(buffer[i][n:], f.channel_buffers[i][f.channel_buffer_start:f.channel_buffer_start+k])
			}
			for i := z; i < channels; i++ {
				for j := 0; j < k; j++ {
					buffer[i][n+j] = 0
				}
			}
		}
		n += k
		f.channel_buffer_start += k
		if n == num_samples {
			break
		}
		if StbVorbisGetFrameFloat(f, nil, &outputs) == 0 {
			break
		}
	}
	return n
}
