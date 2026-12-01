# Set the application name used in generated binaries.
APP := gophertyper
# Set the Vosk language models downloaded by download-models; override for CI jobs.
MODEL_LANGUAGES ?= en-US ru-RU uk-UA es-ES
# Native components included in the default full build; override to select components.
BUILD_TAGS ?= malgo,vosk,whisper,parakeet,hotkey,typer

# Run recipes with Bash so shell syntax and strict error handling work consistently.
SHELL := bash
# Stop recipes on command errors, unset variables, and failed pipeline commands.
.SHELLFLAGS := -euo pipefail -c
# Run all lines in each recipe in one shell, preserving variables between lines.
.ONESHELL:

# Declare every command target phony so same-named files cannot suppress execution.
.PHONY: verify-tools download-models clear test fmt build build-portable build-windows build-windows-vosk setup-windows

# GNU Make runs this Makefile; install it from MSYS2 with `pacman -S make`.
# Git is needed for repository work; get Git for Windows from git-scm.com or MSYS2.
# cc is the generic C compiler expected by native tooling; install MSYS2 GCC with `pacman -S gcc`.
# gcc compiles the Windows CGO app and Whisper C sources; install `mingw-w64-x86_64-gcc` in MSYS2 MINGW64.
# g++ compiles Whisper C++ sources; it is included with GCC in the MSYS2 MINGW64 toolchain.
# mingw32-make is CMake's Whisper backend; install `mingw-w64-x86_64-make` in MSYS2 MINGW64.
# Go builds and tests the application; install Go 1.22+ from go.dev/dl.
# gofmt formats Go sources; it is included with the Go installation.
# CMake configures and builds whisper.cpp; install it from cmake.org or MSYS2.
# curl downloads the Vosk SDK, Whisper source, and speech models; it is included with Git for Windows or MSYS2.
# unzip extracts the downloaded SDK, source, and model archives; install it from MSYS2 with `pacman -S unzip`.
# sha256sum verifies the Whisper model download; install it from MSYS2 coreutils.
# cut reads the checksum from sha256sum output; install it from MSYS2 coreutils.
# find removes generated test artifacts; install it from MSYS2 findutils.
# cp copies executables, DLLs, and models into the distribution; install it from MSYS2 coreutils.
# mkdir creates build and distribution directories; install it from MSYS2 coreutils.
# sed updates the packaged configuration; install it from MSYS2.
# rm removes temporary build-check files; install it from MSYS2 coreutils.
# mv installs completed model downloads atomically; install it from MSYS2 coreutils.
# Verify required build, test, formatting, and packaging commands before starting.
verify-tools:
	# Record missing utilities while continuing so one run reports every problem.
	missing=0
	# Define a helper that accepts either a Unix command name or its Windows .exe name.
	check_tool() {
		# Save the readable utility name for the diagnostic.
		tool_name=$$1
		# Remove the readable name and leave the command candidates.
		shift
		# Try each supported command spelling.
		for candidate in "$$@"; do
			# Report the resolved command and stop checking this utility.
			if command -v "$$candidate" >/dev/null 2>&1; then
				printf 'Found %-14s (%s)\n' "$$tool_name" "$$candidate"
				return 0
			# Close the command availability check.
			fi
		# Close the command candidate loop.
		done
		# Report the missing utility and allow the remaining checks to run.
		printf 'Missing required command: %s\n' "$$tool_name" >&2
		# Mark the verification as failed.
		missing=1
	# Close the command-check helper.
	}
	# Check all common command-line utilities used by the project.
	for tool in make git cc go gofmt cmake curl unzip sha256sum cut find cp mkdir sed rm mv; do
		# Accept both Unix-style and Windows executable spellings.
		check_tool "$$tool" "$$tool" "$$tool.exe"
	# Close the required utility loop.
	done
	# Check the Windows C/C++ compilers and CMake's MinGW build backend.
	check_tool gcc gcc gcc.exe
	# Check the C++ compiler used to build Whisper.
	check_tool g++ g++ g++.exe
	# Check the make implementation required by the Whisper CMake generator.
	check_tool mingw32-make mingw32-make mingw32-make.exe
	# Return a failing status after reporting every missing utility.
	if [ "$$missing" -ne 0 ]; then
		# Point to the per-tool installation guidance above.
		echo 'Install missing utilities using the sources listed in the Makefile comments.' >&2
		# Stop with a failure status when any required tool is unavailable.
		exit 1
	# Close the missing utility check.
	fi
	# Confirm that all required commands are available.
	echo 'All required command-line tools are available.'

# Run all Go package tests.
test:
	go test ./cmd/... ./internal/...

# Format Go source files in the module.
fmt:
	gofmt -w $$(go list -f '{{range .GoFiles}}{{$.Dir}}/{{.}} {{end}}' ./...)

# Build the complete native Windows application by default.
build: build-windows-vosk

# Build the application for the host OS without native recognizers or microphone capture.
build-portable:
	# Create the output directory if it does not exist.
	mkdir -p bin
	# Compile the application into the host-specific bin directory.
	go build -o bin/$(APP) ./cmd/app

# Build a portable Windows executable without native audio or recognizers.
build-windows:
	# Create the directory for Windows distribution files.
	mkdir -p dist
	# Cross-compile the app for Windows x64 with CGO disabled.
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags '-H=windowsgui' -o dist/$(APP).exe ./cmd/app

# Install dependencies, compile Vosk and Whisper, and package a complete Windows build.
build-windows-vosk: setup-windows
	# Create the output and dependency directories.
	mkdir -p dist third_party
	# Locate MinGW-w64 GCC, accepting either its Windows or Unix-style command name.
	gcc_path=$$(command -v gcc.exe || command -v gcc || true)
	# Stop with an actionable message if the C compiler is unavailable.
	if [ -z "$$gcc_path" ]; then
		# Name the missing tool and its required MinGW-w64 target.
		echo 'CGO needs a MinGW-w64 x86_64 GCC on PATH, including Windows headers.' >&2
		# Abort because native Windows compilation cannot proceed without GCC.
		exit 1
	# Close the compiler availability check.
	fi
	# Name a temporary source file used to verify Windows SDK headers.
	header_check=third_party/windows-header-check.c
	# Remove the temporary header check even when a later command fails.
	trap 'rm -f "$$header_check"' EXIT
	# Generate a small C source file that includes the Windows API header.
	printf '#include <windows.h>\n' > "$$header_check"
	# Check that the selected compiler can find Windows headers.
	if ! "$$gcc_path" -fsyntax-only "$$header_check"; then
		# Explain how to fix an incomplete MinGW-w64 installation.
		echo 'MinGW-w64 was found, but it cannot include windows.h. Install/repair the x86_64 Windows headers.' >&2
		# Stop before attempting a CGO build that cannot succeed.
		exit 1
	# Close the Windows-header check.
	fi
	# Build the native Whisper library when selected by BUILD_TAGS.
	if [[ ",$(BUILD_TAGS)," == *,whisper,* ]]; then
	# Locate the MinGW make program required by the Whisper CMake generator.
	make_path=$$(command -v mingw32-make.exe || command -v mingw32-make || true)
	# Report the missing MinGW make program and stop if unavailable.
	if [ -z "$$make_path" ]; then
		# Explain that the MinGW-w64 build utility is required.
		echo 'Building whisper.cpp requires mingw32-make.exe from MinGW-w64.' >&2
		# Abort because CMake cannot use the required generator without make.
		exit 1
	# Close the MinGW make availability check.
	fi
	# Locate the MinGW-w64 C++ compiler used to compile Whisper.
	gxx_path=$$(command -v g++.exe || command -v g++ || true)
	# Report the missing C++ compiler and stop if unavailable.
	if [ -z "$$gxx_path" ]; then
		# Explain that the MinGW-w64 C++ compiler is required.
		echo 'Building whisper.cpp requires the MinGW-w64 C++ compiler g++.' >&2
		# Abort because Whisper source needs a C++ compiler.
		exit 1
	# Close the C++ compiler availability check.
	fi
	# Point to the Whisper source installed by the setup target.
	whisper_source=third_party/whisper-src/whisper.cpp-1.9.6
	# Choose the directory where CMake builds Whisper.
	whisper_build=third_party/whisper-build
	# Explain that the following CMake configuration is CPU-only.
	echo 'Configuring the CPU-only whisper.cpp library...'
	# List the options used to configure Whisper with MinGW-w64.
	cmake_args=(
		# Use the downloaded Whisper source and its dedicated build directory.
		-S "$$whisper_source"
		# Keep all generated CMake files in the local Whisper build directory.
		-B "$$whisper_build"
		# Generate makefiles compatible with MinGW-w64.
		-G 'MinGW Makefiles'
		# Pin CMake to the detected MinGW build tools.
		"-DCMAKE_MAKE_PROGRAM=$$make_path"
		# Use the detected MinGW C compiler.
		"-DCMAKE_C_COMPILER=$$gcc_path"
		# Use the detected MinGW C++ compiler.
		"-DCMAKE_CXX_COMPILER=$$gxx_path"
		# Build an optimized release version.
		-DCMAKE_BUILD_TYPE=Release
		# Disable development extras and tests not needed by the app.
		-DWHISPER_BUILD_IS_DEV=OFF
		# Avoid building the dependency project's test suite.
		-DWHISPER_BUILD_TESTS=OFF
		# Disable command-line examples.
		-DWHISPER_BUILD_EXAMPLES=OFF
		# Keep the optional Whisper server out of the distribution.
		-DWHISPER_BUILD_SERVER=OFF
		# Disable host-specific CPU tuning and OpenMP for portability.
		-DGGML_NATIVE=OFF
		# Avoid an OpenMP runtime dependency in the packaged binary.
		-DGGML_OPENMP=OFF
		# Build static libraries that the Go application links directly.
		-DBUILD_SHARED_LIBS=OFF
	# Finish collecting the CMake configuration arguments.
	)
	CC="$$gcc_path" CXX="$$gxx_path" CFLAGS= CXXFLAGS= cmake "$${cmake_args[@]}"
	cmake --build "$$whisper_build" --config Release --target whisper --parallel 4
	fi
	# Point CGO at the extracted SDK directory containing vosk_api.h and libvosk.lib.
	vosk_sdk=$$(pwd)/third_party/vosk-sdk/vosk-win64-0.3.45
	# Start CGO search paths empty and add only enabled native backends.
	cgo_cppflags=
	cgo_ldflags=
	if [[ ",$(BUILD_TAGS)," == *,vosk,* ]]; then
		cgo_cppflags="$$cgo_cppflags -I$$vosk_sdk"
		cgo_ldflags="$$cgo_ldflags -L$$vosk_sdk"
	fi
	whisper_source=$$(pwd)/third_party/whisper-src/whisper.cpp-1.9.6
	whisper_build=$$(pwd)/third_party/whisper-build
	if [[ ",$(BUILD_TAGS)," == *,whisper,* ]]; then
		cgo_cppflags="$$cgo_cppflags -I$$whisper_source/include -I$$whisper_source/ggml/include -I$$whisper_build/ggml/src"
		cgo_ldflags="$$cgo_ldflags -L$$whisper_build/src -L$$whisper_build/ggml/src"
	fi
	# Compile with the Windows compiler and selected native component tags.
	# CGO_CPPFLAGS locates native headers; CGO_LDFLAGS locates Vosk and Whisper libraries.
	# Clear inherited CGO flags so unrelated machine-wide settings cannot override this build.
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="$$gcc_path" CGO_CFLAGS= CGO_CXXFLAGS= CGO_CPPFLAGS="$$cgo_cppflags" CGO_LDFLAGS="$$cgo_ldflags" go build -tags '$(BUILD_TAGS)' -ldflags '-H=windowsgui' -o dist/$(APP).exe ./cmd/app
	# Create the distribution directory for speech models.
	mkdir -p dist/models
	# Package only runtime assets for enabled recognizers.
	if [[ ",$(BUILD_TAGS)," == *,vosk,* ]]; then
		cp -f third_party/vosk-sdk/vosk-win64-0.3.45/*.dll dist/
		cp -R models/vosk-model-small-en-us-0.15 dist/models/
	fi
	if [[ ",$(BUILD_TAGS)," == *,whisper,* ]]; then
		cp -f models/ggml-base.en.bin dist/models/ggml-base.en.bin
	fi
	if [[ ",$(BUILD_TAGS)," == *,parakeet,* ]]; then
		sherpa_module=$$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-windows/v2)
		# Go prints native Windows paths; convert them for Git Bash/MSYS file utilities.
		if [[ "$$sherpa_module" == [A-Za-z]:\\* ]]; then
			drive=$$(printf '%s' "$${sherpa_module:0:1}" | tr '[:upper:]' '[:lower:]')
			sherpa_module="/$$drive/$${sherpa_module:3}"
			sherpa_module=$${sherpa_module//\\//}
		fi
		cp -f "$$sherpa_module"/lib/x86_64-pc-windows-gnu/*.dll dist/
	fi
	# Include the configuration with in-process Whisper settings.
	cp -f settings.example.conf dist/settings.conf
	# Report the path of the completed Windows executable.
	echo "Built: dist/$(APP).exe"

# Download and install Vosk and Whisper build dependencies and, unless skipped, models.
setup-windows:
	# Store downloaded archives under third_party.
	download_dir=third_party/downloads
	# Store the extracted Vosk SDK under third_party.
	sdk_dir=third_party/vosk-sdk
	# Select the Vosk English model directory.
	model_dir=models/vosk-model-small-en-us-0.15
	# Select the cached Vosk model archive.
	model_archive=models/vosk-model-small-en-us-0.15.zip
	# Select the cached Vosk SDK archive.
	sdk_archive="$$download_dir/vosk-win64-0.3.45.zip"
	# Select the extracted Vosk SDK directory.
	sdk_extracted="$$sdk_dir/vosk-win64-0.3.45"
	# Select the cached Whisper source archive.
	whisper_archive="$$download_dir/whisper.cpp-v1.9.6.zip"
	# Select the directory where Whisper source is extracted.
	whisper_source_root=third_party/whisper-src
	# Select the expected extracted Whisper source directory.
	whisper_source="$$whisper_source_root/whisper.cpp-1.9.6"
	# Select the Whisper model destination.
	whisper_model=models/ggml-base.en.bin
	# Select the cached Whisper model archive.
	whisper_model_archive="$$download_dir/ggml-base.en.bin"
	# Allow setup-only runs to skip downloading large model files.
	skip_model="$(SKIP_MODEL)"
	# Create directories for cached downloads, extracted SDK files, and models.
	mkdir -p "$$download_dir" "$$sdk_dir" models
	# Download and extract the Vosk SDK if its header, import library, or runtime DLL is missing.
	if [ ! -f "$$sdk_extracted/vosk_api.h" ] || [ ! -f "$$sdk_extracted/libvosk.lib" ] || [ ! -f "$$sdk_extracted/libvosk.dll" ]; then
		# Download the Vosk SDK archive when it is not cached.
		if [ ! -f "$$sdk_archive" ]; then
			# Announce the Vosk SDK download.
			echo 'Downloading official Vosk 0.3.45 Windows x64 SDK...'
			# Fetch the official Windows x64 SDK archive with retries.
			curl -fL --retry 3 -o "$$sdk_archive" 'https://github.com/alphacep/vosk-api/releases/download/v0.3.45/vosk-win64-0.3.45.zip'
		# Close the SDK download check.
		fi
		# Extract the SDK if any required extracted file is missing.
		if [ ! -f "$$sdk_extracted/vosk_api.h" ] || [ ! -f "$$sdk_extracted/libvosk.lib" ] || [ ! -f "$$sdk_extracted/libvosk.dll" ]; then
			# Unpack the SDK archive into the tool cache.
			unzip -o "$$sdk_archive" -d "$$sdk_dir"
		# Close the SDK extraction check.
		fi
	# Close the Vosk SDK availability check.
	fi
	# Download and install the Vosk model unless model downloads were skipped.
	if [ "$$skip_model" != 1 ] && [ ! -f "$$model_dir/am/final.mdl" ]; then
		# Download the Vosk model archive when it is not cached.
		if [ ! -f "$$model_archive" ]; then
			# Announce the compact English model download.
			echo 'Downloading the official compact English Vosk model...'
			# Fetch the official Vosk model archive with retries.
			curl -fL --retry 3 -o "$$model_archive" 'https://alphacephei.com/vosk/models/vosk-model-small-en-us-0.15.zip'
		# Close the Vosk model download check.
		fi
		# Extract the Vosk model under the models directory.
		unzip -o "$$model_archive" -d models
	# Close the Vosk model installation check.
	fi
	# Download and extract Whisper source if its CMake project is missing.
	if [ ! -f "$$whisper_source/CMakeLists.txt" ]; then
		# Download the source archive when it is not cached.
		if [ ! -f "$$whisper_archive" ]; then
			# Announce the Whisper source download.
			echo 'Downloading official whisper.cpp v1.9.6 source...'
			# Fetch the official Whisper v1.9.6 source archive with retries.
			curl -fL --retry 3 -o "$$whisper_archive" 'https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v1.9.6.zip'
		# Close the Whisper archive download check.
		fi
		# Ensure the Whisper source extraction directory exists.
		mkdir -p "$$whisper_source_root"
		# Extract the Whisper source archive into its tool directory.
		unzip -o "$$whisper_archive" -d "$$whisper_source_root"
	# Close the Whisper source installation check.
	fi
	# Download and verify the Whisper model unless model downloads were skipped.
	if [ "$$skip_model" != 1 ] && [ ! -f "$$whisper_model" ]; then
		# Download the Whisper model archive when it is not cached.
		if [ ! -f "$$whisper_model_archive" ]; then
			# Announce the Whisper model download.
			echo 'Downloading the official quantized-format Whisper base.en model...'
			# Fetch the official quantized Whisper model with retries.
			curl -fL --retry 3 -o "$$whisper_model_archive" 'https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-base.en.bin'
		# Close the Whisper model archive download check.
		fi
		# Calculate SHA-256 to validate the downloaded model before installation.
		model_hash=$$(sha256sum "$$whisper_model_archive" | cut -d ' ' -f 1)
		# Reject a model archive that does not match the expected checksum.
		if [ "$$model_hash" != a03779c86df3323075f5e796cb2ce5029f00ec8869eee3fdfb897afe36c6d002 ]; then
			# Report the actual checksum to help diagnose the mismatch.
			echo "Whisper model checksum mismatch: $$model_hash" >&2
			# Stop before copying an unverified model into the project.
			exit 1
		# Close the Whisper checksum check.
		fi
		# Install the verified Whisper model at its expected path.
		cp -f "$$whisper_model_archive" "$$whisper_model"
	# Close the Whisper model installation check.
	fi
	# Confirm that the Vosk C header is present in the extracted SDK.
	test -f "$$sdk_extracted/vosk_api.h" || { echo "Vosk header was not found in $$sdk_extracted." >&2; exit 1; }
	# Confirm that the Vosk import library is present in the extracted SDK.
	test -f "$$sdk_extracted/libvosk.lib" || { echo "Vosk import library was not found in $$sdk_extracted." >&2; exit 1; }
	# Require the Vosk model unless it was intentionally skipped.
	if [ "$$skip_model" != 1 ] && [ ! -f "$$model_dir/am/final.mdl" ]; then
		# Explain which expected Vosk model file is missing.
		echo "Vosk model was not installed in $$model_dir." >&2
		# Stop because setup did not provide the requested model.
		exit 1
	# Close the Vosk model validation check.
	fi
	# Confirm that the Whisper source was extracted successfully.
	test -f "$$whisper_source/CMakeLists.txt" || { echo "whisper.cpp source was not installed in $$whisper_source." >&2; exit 1; }
	# Require the Whisper model unless it was intentionally skipped.
	if [ "$$skip_model" != 1 ] && [ ! -f "$$whisper_model" ]; then
		# Explain which Whisper model file is missing.
		echo "Whisper model was not installed in $$whisper_model." >&2
		# Stop because setup did not provide the requested model.
		exit 1
	# Close the Whisper model validation check.
	fi
	# Confirm that all requested speech dependencies are ready.
	echo 'Windows speech dependencies are ready.'

# Download the selected Vosk language models and the shared multilingual Whisper base model.
# Active Vosk archives are listed at https://alphacephei.com/vosk/models.
download-models:
	# Store Vosk archives and extracted language models under third_party/models/vosk.
	vosk_model_dir=third_party/models/vosk
	# Store the shared Whisper model under third_party/models/whisper.
	whisper_model_dir=third_party/models/whisper
	# Create the model directories if they do not exist.
	mkdir -p "$$vosk_model_dir" "$$whisper_model_dir"
	# Iterate over the requested language codes so CI can select a subset.
	for language in $(MODEL_LANGUAGES); do
		# Map active language codes to official Vosk model archives.
		case "$$language" in
			# Download the compact US English model.
			en-US) model_name=vosk-model-small-en-us-0.15 ;;
			# Download the compact Russian model.
			ru-RU) model_name=vosk-model-small-ru-0.22 ;;
			# Download the compact Ukrainian model.
			uk-UA) model_name=vosk-model-small-uk-v3-nano ;;
			# Download the compact Spanish model.
			es-ES) model_name=vosk-model-small-es-0.42 ;;
			# Optional official Vosk model mappings; uncomment a case to enable a language.
			# en-IN) model_name=vosk-model-small-en-in-0.4 ;;
			# zh-CN) model_name=vosk-model-small-cn-0.22 ;;
			# fr-FR) model_name=vosk-model-small-fr-0.22 ;;
			# de-DE) model_name=vosk-model-small-de-0.15 ;;
			# pt-BR) model_name=vosk-model-small-pt-0.3 ;;
			# el-GR) model_name=vosk-model-el-gr-0.7 ;;
			# tr-TR) model_name=vosk-model-small-tr-0.3 ;;
			# vi-VN) model_name=vosk-model-small-vn-0.4 ;;
			# it-IT) model_name=vosk-model-small-it-0.22 ;;
			# nl-NL) model_name=vosk-model-small-nl-0.22 ;;
			# ca-ES) model_name=vosk-model-small-ca-0.4 ;;
			# ar) model_name=vosk-model-ar-mgb2-0.4 ;;
			# ar-TN) model_name=vosk-model-small-ar-tn-0.1-linto ;;
			# fa-IR) model_name=vosk-model-small-fa-0.42 ;;
			# tl-PH) model_name=vosk-model-tl-ph-generic-0.6 ;;
			# kk-KZ) model_name=vosk-model-small-kz-0.42 ;;
			# sv-SE) model_name=vosk-model-small-sv-rhasspy-0.15 ;;
			# ja-JP) model_name=vosk-model-small-ja-0.22 ;;
			# eo) model_name=vosk-model-small-eo-0.42 ;;
			# hi-IN) model_name=vosk-model-small-hi-0.22 ;;
			# cs-CZ) model_name=vosk-model-small-cs-0.4-rhasspy ;;
			# pl-PL) model_name=vosk-model-small-pl-0.22 ;;
			# uz-UZ) model_name=vosk-model-small-uz-0.22 ;;
			# ko-KR) model_name=vosk-model-small-ko-0.22 ;;
			# br-FR) model_name=vosk-model-br-0.8 ;;
			# gu-IN) model_name=vosk-model-small-gu-0.42 ;;
			# tg-TJ) model_name=vosk-model-small-tg-0.22 ;;
			# te-IN) model_name=vosk-model-small-te-0.42 ;;
			# ky-KG) model_name=vosk-model-small-ky-0.42 ;;
			# ka-GE) model_name=vosk-model-small-ka-0.42 ;;
			# Stop with a clear error for unsupported or still-commented languages.
			*) echo "Unsupported MODEL_LANGUAGES code: $$language" >&2; exit 1 ;;
		# Finish selecting this language model.
		esac
		# Build the archive URL and cache path from the selected official model name.
		model_url="https://alphacephei.com/vosk/models/$$model_name.zip"
		# Reuse the cached model archive when it is already present.
		archive="$$vosk_model_dir/$$model_name.zip"
		# Skip extraction when the model is already installed.
		if [ ! -f "$$vosk_model_dir/$$model_name/am/final.mdl" ]; then
			# Download the official Vosk archive only if it is not cached.
			if [ ! -f "$$archive" ]; then
				# Download to a temporary file so an interrupted transfer is never cached as complete.
				temporary_archive="$$archive.part"
				# Remove an incomplete archive if a later command fails.
				trap 'rm -f "$$temporary_archive"' EXIT
				# Fetch the selected Vosk model with retries.
				curl -fL --retry 3 -o "$$temporary_archive" "$$model_url"
				# Move the complete archive into the cache.
				mv -f "$$temporary_archive" "$$archive"
				# Clear the cleanup trap after the archive is installed.
				trap - EXIT
			# Finish checking the model archive cache.
			fi
			# Extract the Vosk model into its dedicated language-model directory.
			unzip -o "$$archive" -d "$$vosk_model_dir"
			# Verify extraction produced the expected acoustic model.
			test -f "$$vosk_model_dir/$$model_name/am/final.mdl"
		# Finish checking whether this Vosk model is installed.
		fi
	# Finish processing the requested language codes.
	done
	# Set the path for the Whisper multilingual base model shared by supported languages.
	whisper_model="$$whisper_model_dir/ggml-base.bin"
	# Download the shared Whisper model only when it is not already present.
	if [ ! -f "$$whisper_model" ]; then
		# Use a temporary file so a failed transfer cannot look like a complete model.
		temporary_whisper_model="$$whisper_model.part"
		# Remove an incomplete model if the download or installation fails.
		trap 'rm -f "$$temporary_whisper_model"' EXIT
		# Fetch the official whisper.cpp multilingual base model for CI and local use.
		curl -fL --retry 3 -o "$$temporary_whisper_model" 'https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-base.bin'
		# Install the completed Whisper model file.
		mv -f "$$temporary_whisper_model" "$$whisper_model"
		# Clear the cleanup trap after the model is installed.
		trap - EXIT
	# Finish checking the Whisper model file.
	fi
	# Report the location of all downloaded model files.
	echo "Vosk models are ready in $$vosk_model_dir; Whisper models are ready in $$whisper_model_dir."

# Remove project build/download artifacts and Go build/test caches shared by this machine.
clear:
	# Delete the application binaries and generated distribution/build directories.
	rm -rf bin dist build out main
	# Delete downloaded speech models and third-party SDK, source, build, and archive directories.
	rm -rf models third_party/models third_party/downloads third_party/vosk-sdk third_party/whisper-src third_party/whisper-build
	# Remove third-party smoke-test inputs, reports, logs, and any leftover compiler check file.
	rm -f third_party/silence.wav third_party/vosk-smoke.go third_party/vosk-smoke.log third_party/whisper-artifacts.json third_party/whisper-smoke.log third_party/windows-header-check.c
	# Remove project-local caches and temporary directories.
	rm -rf .cache go-build tmp temp
	# Remove any untracked vendored dependencies without touching tracked files.
	git clean -fdx -- vendor
	# Remove common Go test binaries and coverage reports generated in the project root.
	find . -maxdepth 1 -type f \( -name '*.test' -o -name '*.out' -o -name '*.coverprofile' -o -name 'coverage.*' -o -name 'profile.cov' \) -delete
	# Clear the Go build and test caches shared across projects on this machine.
	go clean -cache -testcache
	# Confirm that the requested cleanup completed.
	echo 'Project artifacts and Go build/test caches cleared.'
