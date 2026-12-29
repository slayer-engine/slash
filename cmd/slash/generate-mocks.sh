#!/bin/sh
set -eu
cd "$(dirname "$0")"
GOWORK=off go tool mockgen -destination named_mock_test.go -package main \
	github.com/slayer-engine/slayer/scene/named Listed
GOWORK=off go tool mockgen -source rash_loop.go \
	-destination rash_loop_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_draw.go \
	-destination rash_draw_mock_test.go -package main
GOWORK=off go tool mockgen -source code_game.go \
	-destination code_game_mock_test.go -package main
GOWORK=off go tool mockgen -source view.go \
	-destination view_mock_test.go -package main
GOWORK=off go tool mockgen -source fileops.go \
	-destination fileops_mock_test.go -package main
GOWORK=off go tool mockgen -source sketch_make.go \
	-destination sketch_make_mock_test.go -package main
GOWORK=off go tool mockgen -destination net_listener_mock_test.go \
	-package main net Listener
GOWORK=off go tool mockgen -source session_seams.go \
	-destination session_seams_mock_test.go -package main
GOWORK=off go tool mockgen -destination io_writer_mock_test.go \
	-package main io Writer
GOWORK=off go tool mockgen -source rash_native_seams.go \
	-destination rash_native_seams_mock_test.go -package main
GOWORK=off go tool mockgen -destination context_mock_test.go -package main \
	context Context
GOWORK=off go tool mockgen -source rash_voxel_sketch_seams.go \
	-destination rash_voxel_sketch_seams_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_receipt_disk.go \
	-destination rash_receipt_disk_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_author_transcript.go \
	-destination rash_author_transcript_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_gadget_seams.go \
	-destination rash_gadget_seams_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_power_seams.go \
	-destination rash_power_seams_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_studio_seams.go \
	-destination rash_studio_seams_mock_test.go -package main
GOWORK=off go tool mockgen -destination assembly_provider_mock_test.go \
	-package main github.com/slayer-engine/manufactory/gadgets/assembly Provider
GOWORK=off go tool mockgen -source rash_generated_engine_files.go \
	-destination rash_generated_engine_files_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_rotary_study.go \
	-destination rash_rotary_study_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_new_sketch.go \
	-destination rash_new_sketch_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_source.go \
	-destination rash_source_mock_test.go -package main
GOWORK=off go tool mockgen -destination rash_ask_transport_mock_test.go \
	-package main -mock_names RoundTripper=MockModelTransport \
	net/http RoundTripper
GOWORK=off go tool mockgen -destination rash_ask_body_mock_test.go \
	-package main -mock_names Reader=MockReplyBody io Reader
GOWORK=off go tool mockgen -source rash_subject_frame_seams.go \
	-destination rash_subject_frame_seams_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_lettering_rescue_seams.go \
	-destination rash_lettering_rescue_seams_mock_test.go -package main
GOWORK=off go tool mockgen -source rash_gadget_catalog_seams.go \
	-destination rash_gadget_catalog_seams_mock_test.go -package main
