# Third-party notices

e-drive is licensed under the GNU Affero General Public License v3.0 (see `LICENSE`). It includes or uses the
third-party components listed below, each under its own licence. This file is generated: do not edit it by hand.
Regenerate it with `scripts/gen-notices.sh` (Docker required); CI fails when it is out of date or when a licence is
not on the allow-list.

## Summary

Code linked into or bundled with the `edrive` binary (25 Go modules, 24 web packages):

| Licence | Components |
|---|---|
| BSD-2-Clause | 3 |
| BSD-3-Clause | 13 |
| BSD-3-Clause AND MIT AND Public-Domain | 1 |
| ISC | 1 |
| MIT | 31 |

All of them are permissive licences, compatible with distributing the combined binary under AGPL-3.0 (an allow-list
enforced by the generator rejects any other or unknown licence). The Alpine packages of the Docker image are
separate programs (see below).

## Go modules

Linked into the server binary (`go list -deps ./cmd/edrive`, linux/amd64 and linux/arm64, `CGO_ENABLED=0`).
`modernc.org/sqlite` and `modernc.org/libc` are transpilations of SQLite (public domain, "blessing") and of the C library; their licence files are listed with the module.

| Component | Version | Licence | Copyright | URL |
|---|---|---|---|---|
| Go standard library | see apps/server/go.mod | BSD-3-Clause | Copyright 2009 The Go Authors. | https://go.dev/ |
| github.com/dustin/go-humanize | v1.1.0 | MIT | Copyright (c) 2005-2008 Dustin Sallings <dustin@spy.net> | https://pkg.go.dev/github.com/dustin/go-humanize |
| github.com/evanoberholster/imagemeta | v1.0.0 | MIT | Copyright (c) 2019-2023 Evan Oberholster | https://pkg.go.dev/github.com/evanoberholster/imagemeta |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause | Copyright (c) 2009,2014 Google Inc. All rights reserved. | https://pkg.go.dev/github.com/google/uuid |
| github.com/klauspost/cpuid/v2 | v2.4.0 | MIT | Copyright (c) 2015 Klaus Post | https://pkg.go.dev/github.com/klauspost/cpuid/v2 |
| github.com/mfridman/interpolate | v0.2.0 | MIT | Copyright (c) 2014-2017 Buildkite Pty Ltd; Copyright (c) 2023 Michael Fridman | https://pkg.go.dev/github.com/mfridman/interpolate |
| github.com/philhofer/fwd | v1.2.0 | MIT | Copyright (c) 2014-2015, Philip Hofer | https://pkg.go.dev/github.com/philhofer/fwd |
| github.com/pkg/errors | v0.9.1 | BSD-2-Clause | Copyright (c) 2015, Dave Cheney <dave@cheney.net> | https://pkg.go.dev/github.com/pkg/errors |
| github.com/pressly/goose/v3 | v3.30.2 | MIT |  | https://pkg.go.dev/github.com/pressly/goose/v3 |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause | Copyright (c) 2012 The Go Authors. All rights reserved. | https://pkg.go.dev/github.com/remyoudompheng/bigfft |
| github.com/tinylib/msgp | v1.6.3 | MIT | Copyright (c) 2014 Philip Hofer | https://pkg.go.dev/github.com/tinylib/msgp |
| github.com/tus/tusd/v2 | v2.10.4 | MIT | Copyright (c) 2013-2017 Transloadit Ltd and Contributors | https://pkg.go.dev/github.com/tus/tusd/v2 |
| github.com/zeebo/xxh3 | v1.1.0 | BSD-2-Clause | Copyright (c) 2012-2014, Yann Collet; Copyright (c) 2019, Jeff Wendling | https://pkg.go.dev/github.com/zeebo/xxh3 |
| go.uber.org/multierr | v1.11.0 | MIT | Copyright (c) 2017-2021 Uber Technologies, Inc. | https://pkg.go.dev/go.uber.org/multierr |
| golang.org/x/crypto | v0.60.0 | BSD-3-Clause | Copyright 2009 The Go Authors. | https://pkg.go.dev/golang.org/x/crypto |
| golang.org/x/exp | v0.0.0-20261109185158-a52e3aef5920 | BSD-3-Clause | Copyright 2009 The Go Authors. | https://pkg.go.dev/golang.org/x/exp |
| golang.org/x/image | v0.48.0 | BSD-3-Clause | Copyright 2009 The Go Authors. | https://pkg.go.dev/golang.org/x/image |
| golang.org/x/sync | v0.25.0 | BSD-3-Clause | Copyright 2009 The Go Authors. | https://pkg.go.dev/golang.org/x/sync |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause | Copyright 2009 The Go Authors. | https://pkg.go.dev/golang.org/x/sys |
| golang.org/x/text | v0.44.0 | BSD-3-Clause | Copyright 2009 The Go Authors. | https://pkg.go.dev/golang.org/x/text |
| lukechampine.com/blake3 | v1.5.3 | MIT | Copyright (c) 2020 Luke Champine | https://pkg.go.dev/lukechampine.com/blake3 |
| modernc.org/libc | v1.80.2 | BSD-3-Clause | Copyright (c) 2017 The Libc Authors. All rights reserved. | https://pkg.go.dev/modernc.org/libc |
| modernc.org/mathutil | v1.7.1 | BSD-3-Clause | Copyright (c) 2014 The mathutil Authors. All rights reserved. | https://pkg.go.dev/modernc.org/mathutil |
| modernc.org/memory | v1.12.1 | BSD-3-Clause | Copyright (c) 2017 The Memory Authors. All rights reserved.; Copyright (c) 2009 The Go Authors. All rights reserved.; Copyright (c) 2011, Evan Shaw <edsrzf@gmail.com> | https://pkg.go.dev/modernc.org/memory |
| modernc.org/sqlite | v1.64.0 | BSD-3-Clause AND MIT AND Public-Domain | Copyright (c) 2017 The Sqlite Authors. All rights reserved.; Copyright (c) 2024 Alex Garcia | https://pkg.go.dev/modernc.org/sqlite |

## Web interface

Production dependencies of `apps/web` (the full closure of `dependencies`), bundled into the binary by Vite. Development tools (Vite, Vitest, TypeScript...) are not shipped.

| Component | Version | Licence | Copyright | URL |
|---|---|---|---|---|
| @babel/helper-string-parser | 7.29.17 | MIT | Copyright (c) 2014-present Sebastian McKenzie and other contributors | https://github.com/babel/babel |
| @babel/helper-validator-identifier | 7.29.17 | MIT | Copyright (c) 2014-present Sebastian McKenzie and other contributors | https://github.com/babel/babel |
| @babel/parser | 7.29.17 | MIT | Copyright (C) 2012-2014 by various contributors (see AUTHORS) | https://github.com/babel/babel |
| @babel/types | 7.29.17 | MIT | Copyright (c) 2014-present Sebastian McKenzie and other contributors | https://github.com/babel/babel |
| @jridgewell/sourcemap-codec | 1.6.0 | MIT | Copyright 2024 Justin Ridgewell <justin@ridgewell.name> | https://github.com/jridgewell/sourcemaps |
| @vue/compiler-core | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/compiler-dom | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/compiler-sfc | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/compiler-ssr | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/reactivity | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/runtime-core | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/runtime-dom | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/server-renderer | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| @vue/shared | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |
| csstype | 3.2.4 | MIT | Copyright (c) 2017-2018 Fredrik Nicol | https://github.com/frenic/csstype |
| entities | 7.0.1 | BSD-2-Clause | Copyright (c) Felix Böhm | https://github.com/fb55/entities |
| estree-walker | 2.0.2 | MIT | Copyright (c) 2015-20 [these people](https://github.com/Rich-Harris/estree-walker/graphs/contributors) | https://github.com/Rich-Harris/estree-walker |
| magic-string | 0.30.21 | MIT | Copyright 2018 Rich Harris | https://github.com/Rich-Harris/magic-string |
| nanoid | 3.3.20 | MIT | Copyright 2017 Andrey Sitnik <andrey@sitnik.ru> | https://www.npmjs.com/package/nanoid |
| picocolors | 1.1.1 | ISC | Copyright (c) 2021-2024 Oleksii Raspopov, Kostiantyn Denysov, Anton Verinov | https://www.npmjs.com/package/picocolors |
| postcss | 8.5.34 | MIT | Copyright 2013 Andrey Sitnik <andrey@sitnik.es> | https://postcss.org/ |
| qrcode-generator | 2.0.4 | MIT | Author: Kazuhiko Arase | https://github.com/kazuhikoarase/qrcode-generator |
| source-map-js | 1.3.0 | BSD-3-Clause | Copyright (c) 2009-2011, Mozilla Foundation and contributors | https://github.com/7rulnik/source-map-js |
| vue | 3.5.47 | MIT | Copyright (c) 2018-present, Yuxi (Evan) You | https://github.com/vuejs/core |

## Docker image packages

The official image (`deploy/app/Dockerfile`, Alpine Linux) installs the packages below. They are **separate programs**
(`vipsthumbnail`, `ffmpeg`, `pdftotext`, `rsync`, `ssh`...) that e-drive starts as child processes and talks to through
command-line arguments and pipes: they are not linked into the `edrive` binary, which is also published on its own. Shipping
them next to it in one image is mere aggregation and does not extend their licences (GPL or LGPL included) to e-drive.
The corresponding sources of each package are those of the Alpine Linux package (<https://pkgs.alpinelinux.org>) and of the
upstream project listed here. Versions follow the Alpine repository and are not repeated.

93 packages carry a GPL-family licence (GPL, LGPL or AGPL): acl-libs, alpine-baselayout, alpine-baselayout-data, alsa-lib, apk-tools, bubblewrap, busybox, busybox-binsh, cairo, dbus-libs, ffmpeg, ffmpeg-libavcodec, ffmpeg-libavdevice, ffmpeg-libavfilter, ffmpeg-libavformat, ffmpeg-libavutil, ffmpeg-libswresample, ffmpeg-libswscale, fftw-double-libs, freetype, fribidi, gdk-pixbuf, glib, glslang-libs, glycin-image-rs, glycin-svg, graphite2, hwdata-pci, lame-libs, libapk, libasyncns, libblkid, libbluray, libcap2, libde265, libdvdcss, libdvdnav, libdvdread, libexif, libflac, libgcc, libglycin, libgomp, libheif, libheif-aom, libheif-dav1d, libheif-ffmpeg, libheif-jpeg, libheif-libde265, libheif-openjpeg, libheif-rav1e, libheif-svtenc, libheif-x264, libheif-x265, libidn2, libimagequant, libintl, libltdl, libmount, libplacebo, libpulse, librsvg, libseccomp, libsndfile, libssh, libstdc++, libudfread, libunistring, lz4-libs, mbedtls3, mpg123-libs, musl-utils, numactl, pango, poppler, poppler-utils, rsync, scanelf, shared-mime-info, soxr, ssl_client, tdb-libs, v4l-utils-libs, vidstab, vips, vips-heif, vips-jxl, vips-tools, x264-libs, x265-libs, xvidcore, xz-libs, zstd-libs.

| Package | Licence | URL |
|---|---|---|
| acl-libs | LGPL-2.1-or-later AND GPL-2.0-or-later | https://savannah.nongnu.org/projects/acl |
| alpine-baselayout | GPL-2.0-only | https://gitlab.alpinelinux.org/alpine/aports/-/tree/master/main/alpine-baselayout |
| alpine-baselayout-data | GPL-2.0-only | https://gitlab.alpinelinux.org/alpine/aports/-/tree/master/main/alpine-baselayout |
| alpine-keys | MIT | https://alpinelinux.org |
| alpine-release | MIT | https://alpinelinux.org |
| alsa-lib | LGPL-2.1-or-later | https://alsa-project.org/ |
| aom-libs | BSD-2-Clause AND custom | https://aomedia.org/ |
| apk-tools | GPL-2.0-only | https://gitlab.alpinelinux.org/alpine/apk-tools |
| brotli-libs | MIT | https://github.com/google/brotli |
| bubblewrap | LGPL-2.1-or-later | https://github.com/containers/bubblewrap |
| busybox | GPL-2.0-only | https://busybox.net/ |
| busybox-binsh | GPL-2.0-only | https://busybox.net/ |
| c-ares | MIT | https://c-ares.org/ |
| ca-certificates | MPL-2.0 AND MIT | https://www.mozilla.org/en-US/about/governance/policies/security-group/certs/ |
| ca-certificates-bundle | MPL-2.0 AND MIT | https://www.mozilla.org/en-US/about/governance/policies/security-group/certs/ |
| cairo | LGPL-2.1-or-later OR MPL-1.1 | https://cairographics.org/ |
| cfitsio | CFITSIO | https://heasarc.gsfc.nasa.gov/fitsio/ |
| cgif | MIT | https://github.com/dloebl/cgif |
| cjson | MIT | https://github.com/DaveGamble/cJSON |
| dbus-libs | AFL-2.1 OR GPL-2.0-or-later | https://www.freedesktop.org/Software/dbus |
| ffmpeg | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| ffmpeg-libavcodec | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| ffmpeg-libavdevice | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| ffmpeg-libavfilter | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| ffmpeg-libavformat | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| ffmpeg-libavutil | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| ffmpeg-libswresample | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| ffmpeg-libswscale | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/ |
| fftw-double-libs | GPL-2.0-or-later | http://www.fftw.org/ |
| fontconfig | MIT | https://www.freedesktop.org/wiki/Software/fontconfig |
| freetype | FTL OR GPL-2.0-or-later | https://www.freetype.org/ |
| fribidi | LGPL-2.1-or-later | https://github.com/fribidi/fribidi |
| gdk-pixbuf | LGPL-2.1-or-later | https://gitlab.gnome.org/GNOME/gdk-pixbuf |
| glib | LGPL-2.1-or-later | https://developer.gnome.org/glib/ |
| glslang-libs | BSD-3-Clause AND BSD-2-Clause AND MIT AND Apache-2.0 AND GPL-3.0-or-later | https://github.com/KhronosGroup/glslang |
| glycin-image-rs | MPL-2.0 OR LGPL-2.0-or-later | https://gitlab.gnome.org/GNOME/glycin |
| glycin-svg | MPL-2.0 OR LGPL-2.0-or-later | https://gitlab.gnome.org/GNOME/glycin |
| graphite2 | LGPL-2.1-or-later OR MPL-1.1 | https://graphite.sil.org/ |
| harfbuzz | MIT | https://harfbuzz.github.io/ |
| hwdata-pci | GPL-2.0-or-later OR XFree86-1.1 | https://github.com/vcrhonek/hwdata |
| imath | BSD-3-Clause | https://github.com/AcademySoftwareFoundation/Imath |
| json-c | MIT | https://github.com/json-c/json-c/wiki |
| lame-libs | LGPL-2.0-or-later | https://lame.sourceforge.net/ |
| lcms2 | MIT | https://www.littlecms.com |
| libSvtAv1Enc | BSD-3-Clause-Clear | https://github.com/AOMediaCodec/SVT-AV1 |
| libapk | GPL-2.0-only | https://gitlab.alpinelinux.org/alpine/apk-tools |
| libarchive | BSD-2-Clause AND BSD-3-Clause AND Public-Domain | https://libarchive.org/ |
| libass | ISC | https://github.com/libass/libass |
| libasyncns | LGPL-2.0-or-later | https://0pointer.de/lennart/projects/libasyncns/ |
| libblkid | LGPL-2.1-or-later | https://git.kernel.org/cgit/utils/util-linux/util-linux.git |
| libbluray | LGPL-2.1-or-later | https://www.videolan.org/developers/libbluray.html |
| libbsd | BSD-3-Clause | https://libbsd.freedesktop.org/ |
| libbz2 | bzip2-1.0.6 | https://sourceware.org/bzip2/ |
| libcap2 | BSD-3-Clause OR GPL-2.0-only | https://sites.google.com/site/fullycapable/ |
| libcrypto3 | Apache-2.0 | https://www.openssl.org/ |
| libcurl | curl | https://curl.se/ |
| libdav1d | BSD-2-Clause | https://code.videolan.org/videolan/dav1d |
| libde265 | LGPL-3.0-or-later | https://github.com/strukturag/libde265 |
| libdeflate | MIT | https://github.com/ebiggers/libdeflate |
| libdovi | MIT | https://github.com/quietvoid/dovi_tool |
| libdrm | MIT | https://gitlab.freedesktop.org/mesa/drm |
| libdvdcss | GPL-2.0-or-later | http://www.videolan.org/developers/libdvdcss.html |
| libdvdnav | GPL-2.0-or-later | http://dvdnav.mplayerhq.hu/ |
| libdvdread | GPL-2.0-or-later | http://dvdnav.mplayerhq.hu/ |
| libeconf | MIT | https://github.com/openSUSE/libeconf |
| libedit | BSD-3-Clause | https://www.thrysoee.dk/editline |
| libexif | LGPL-2.0-or-later | https://sourceforge.net/projects/libexif/ |
| libexpat | MIT | https://libexpat.github.io/ |
| libffi | MIT | https://sourceware.org/libffi/ |
| libflac | BSD-3-Clause AND GPL-2.0-or-later | https://xiph.org/flac/ |
| libgcc | GPL-2.0-or-later AND LGPL-2.1-or-later | https://gcc.gnu.org |
| libglycin | MPL-2.0 OR LGPL-2.0-or-later | https://gitlab.gnome.org/GNOME/glycin |
| libgomp | GPL-2.0-or-later AND LGPL-2.1-or-later | https://gcc.gnu.org |
| libheif | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-aom | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-dav1d | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-ffmpeg | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-jpeg | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-libde265 | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-openjpeg | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-rav1e | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-svtenc | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-x264 | LGPL-3.0-or-later | https://www.libde265.org/ |
| libheif-x265 | LGPL-3.0-or-later | https://www.libde265.org/ |
| libhwy | Apache-2.0 | https://github.com/google/highway |
| libidn2 | GPL-2.0-or-later OR LGPL-3.0-or-later | https://www.gnu.org/software/libidn#libidn2 |
| libimagequant | GPL-3.0-or-later | https://pngquant.org/lib/ |
| libintl | LGPL-2.1-or-later | https://www.gnu.org/software/gettext/gettext.html |
| libjpeg-turbo | BSD-3-Clause AND IJG AND Zlib | https://libjpeg-turbo.org/ |
| libjxl | Apache-2.0 | https://jpeg.org/jpegxl/ |
| libltdl | LGPL-2.0-or-later AND GPL-2.0-or-later | https://www.gnu.org/software/libtool/ |
| libmd | BSD-3-Clause AND BSD-2-Clause AND ISC AND Beerware AND Public Domain | https://www.hadrons.org/software/libmd/ |
| libmount | LGPL-2.1-or-later | https://git.kernel.org/cgit/utils/util-linux/util-linux.git |
| libncursesw | X11 | https://invisible-island.net/ncurses/ |
| libogg | BSD-3-Clause | https://xiph.org/ogg/ |
| libopenmpt | BSD-3-Clause | https://lib.openmpt.org/libopenmpt/ |
| libpciaccess | X11 | https://xorg.freedesktop.org/ |
| libplacebo | LGPL-2.1-or-later | https://code.videolan.org/videolan/libplacebo |
| libpng | Libpng | http://www.libpng.org |
| libpsl | MIT | https://rockdaboot.github.io/libpsl |
| libpulse | LGPL-2.1-or-later | https://www.freedesktop.org/wiki/Software/PulseAudio/ |
| librist | BSD-2-Clause | https://www.rist.tv/ |
| librsvg | LGPL-2.1-or-later | https://gitlab.gnome.org/GNOME/librsvg |
| libseccomp | LGPL-2.1-or-later | https://github.com/seccomp/libseccomp |
| libsharpyuv | BSD-3-Clause | https://developers.google.com/speed/webp |
| libsndfile | LGPL-2.1-or-later | https://libsndfile.github.io/libsndfile/ |
| libsodium | ISC | https://github.com/jedisct1/libsodium |
| libsrt | MPL-2.0 | https://www.srtalliance.org/ |
| libssh | LGPL-2.1-or-later BSD-2-Clause | https://www.libssh.org/ |
| libssl3 | Apache-2.0 | https://www.openssl.org/ |
| libstdc++ | GPL-2.0-or-later AND LGPL-2.1-or-later | https://gcc.gnu.org |
| libtheora | BSD-3-Clause | https://www.xiph.org |
| libudfread | LGPL-2.1-or-later | https://code.videolan.org/videolan/libudfread |
| libunibreak | Zlib | https://github.com/adah1972/libunibreak |
| libunistring | GPL-2.0-or-later OR LGPL-3.0-or-later | https://www.gnu.org/software/libunistring/ |
| libva | MIT | https://01.org/linuxmedia |
| libvdpau | MIT | https://gitlab.freedesktop.org/vdpau/libvdpau |
| libvorbis | BSD-3-Clause | https://xiph.org/vorbis |
| libvpl | MIT | https://github.com/intel/libvpl |
| libvpx | BSD-3-Clause | https://www.webmproject.org/ |
| libwebp | BSD-3-Clause | https://developers.google.com/speed/webp |
| libwebpdemux | BSD-3-Clause | https://developers.google.com/speed/webp |
| libwebpmux | BSD-3-Clause | https://developers.google.com/speed/webp |
| libx11 | X11 | https://xorg.freedesktop.org/ |
| libxau | MIT | https://xorg.freedesktop.org/ |
| libxcb | MIT | https://xcb.freedesktop.org/ |
| libxdmcp | MIT | https://xorg.freedesktop.org/ |
| libxext | MIT | https://xorg.freedesktop.org/ |
| libxfixes | MIT | https://xorg.freedesktop.org/ |
| libxft | MIT | https://xorg.freedesktop.org/ |
| libxml2 | MIT | https://gitlab.gnome.org/GNOME/libxml2 |
| libxrender | MIT | https://xorg.freedesktop.org/ |
| libxxhash | BSD-2-Clause | https://cyan4973.github.io/xxHash/ |
| libzmq | MPL-2.0 | https://zeromq.org/ |
| lilv-libs | ISC | https://drobilla.net/software/lilv |
| lz4-libs | BSD-2-Clause AND GPL-2.0-or-later | https://github.com/lz4/lz4 |
| mbedtls3 | Apache-2.0 OR GPL-2.0-or-later | https://www.trustedfirmware.org/projects/mbed-tls/ |
| mpg123-libs | LGPL-2.1-only | https://www.mpg123.org/ |
| musl | MIT | https://musl.libc.org/ |
| musl-utils | MIT AND BSD-2-Clause AND GPL-2.0-or-later | https://musl.libc.org/ |
| ncurses-terminfo-base | X11 | https://invisible-island.net/ncurses/ |
| nghttp2-libs | MIT | https://nghttp2.org |
| nspr | MPL-2.0 | https://www.mozilla.org/projects/nspr/ |
| nss | MPL-2.0 | https://developer.mozilla.org/docs/Mozilla/Projects/NSS |
| numactl | LGPL-2.1-only | https://github.com/numactl/numactl |
| openexr-libiex | BSD-3-Clause | https://www.openexr.com/ |
| openexr-libilmthread | BSD-3-Clause | https://www.openexr.com/ |
| openexr-libopenexr | BSD-3-Clause | https://www.openexr.com/ |
| openexr-libopenexrcore | BSD-3-Clause | https://www.openexr.com/ |
| openjpeg | BSD-2-Clause | https://www.openjpeg.org/ |
| openssh-client-common | SSH-OpenSSH | https://www.openssh.com/portable.html |
| openssh-client-default | SSH-OpenSSH | https://www.openssh.com/portable.html |
| openssh-keygen | SSH-OpenSSH | https://www.openssh.com/portable.html |
| opus | BSD-3-Clause | https://www.opus-codec.org/ |
| orc | BSD-2-Clause | https://gstreamer.freedesktop.org/modules/orc.html |
| pango | LGPL-2.1-or-later | https://www.pango.org/ |
| pcre2 | BSD-3-Clause | https://pcre.org/ |
| pixman | MIT | https://gitlab.freedesktop.org/pixman |
| pkgconf | ISC | https://github.com/pkgconf/pkgconf |
| poppler | GPL-2.0-or-later | https://poppler.freedesktop.org/ |
| poppler-utils | GPL-2.0-or-later | https://poppler.freedesktop.org/ |
| popt | MIT | https://github.com/rpm-software-management/popt |
| rav1e-libs | BSD-2-Clause custom | https://github.com/xiph/rav1e |
| rsync | GPL-3.0-or-later | https://rsync.samba.org/ |
| scanelf | GPL-2.0-only | https://wiki.gentoo.org/wiki/Hardened/PaX_Utilities |
| serd-libs | ISC | https://drobilla.net/software/serd |
| shaderc | Apache-2.0 | https://github.com/google/shaderc |
| shared-mime-info | GPL-2.0-or-later | https://www.freedesktop.org/Software/shared-mime-info |
| sndio-libs | ISC | https://sndio.org/ |
| sord-libs | ISC | https://drobilla.net/software/sord |
| soxr | LGPL-2.1-or-later | https://sourceforge.net/projects/soxr/ |
| speexdsp | BSD-3-Clause | https://www.speex.org/ |
| spirv-tools | Apache-2.0 | https://github.com/KhronosGroup/SPIRV-Tools |
| sqlite-libs | blessing | https://www.sqlite.org/ |
| sratom | ISC | https://drobilla.net/software/sratom |
| ssl_client | GPL-2.0-only | https://busybox.net/ |
| su-exec | MIT | https://github.com/ncopa/su-exec |
| tdb-libs | LGPL-3.0-or-later | https://tdb.samba.org/ |
| tiff | libtiff | https://gitlab.com/libtiff/libtiff |
| tzdata | Public-Domain | https://www.iana.org/time-zones |
| v4l-utils-libs | LGPL-2.0-or-later | https://linuxtv.org/ |
| vidstab | GPL-2.0-or-later | http://public.hronopik.de/vid.stab/ |
| vips | LGPL-2.1-or-later | https://www.libvips.org/ |
| vips-heif | LGPL-2.1-or-later | https://www.libvips.org/ |
| vips-jxl | LGPL-2.1-or-later | https://www.libvips.org/ |
| vips-tools | LGPL-2.1-or-later | https://www.libvips.org/ |
| vulkan-loader | Apache-2.0 | https://www.khronos.org/vulkan |
| wayland-libs-client | MIT | https://wayland.freedesktop.org |
| x264-libs | GPL-2.0-or-later | https://www.videolan.org/developers/x264.html |
| x265-libs | GPL-2.0-or-later | https://www.videolan.org/developers/x265.html |
| xvidcore | GPL-2.0-or-later | https://www.xvid.com/ |
| xz-libs | GPL-2.0-or-later AND 0BSD AND Public-Domain AND LGPL-2.1-or-later | https://tukaani.org/xz/ |
| zimg | WTFPL | https://github.com/sekrit-twc/zimg |
| zix-libs | ISC | http://drobilla.net/category/zix |
| zlib | Zlib | https://zlib.net/ |
| zstd-libs | BSD-3-Clause OR GPL-2.0-or-later | https://facebook.github.io/zstd/ |

## Licence texts

The licence and notice files of the Go modules and web packages above, as shipped by their authors.

### Go standard library see apps/server/go.mod

`LICENSE`

~~~~text
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### github.com/dustin/go-humanize v1.1.0

`LICENSE`

~~~~text
Copyright (c) 2005-2008  Dustin Sallings <dustin@spy.net>

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

<http://www.opensource.org/licenses/mit-license.php>
~~~~

### github.com/evanoberholster/imagemeta v1.0.0

`LICENSE`

~~~~text
MIT License

Copyright (c) 2019-2023 Evan Oberholster

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
~~~~

### github.com/google/uuid v1.6.0

`LICENSE`

~~~~text
Copyright (c) 2009,2014 Google Inc. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### github.com/klauspost/cpuid/v2 v2.4.0

`LICENSE`

~~~~text
The MIT License (MIT)

Copyright (c) 2015 Klaus Post

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
~~~~

### github.com/mfridman/interpolate v0.2.0

`LICENSE.txt`

~~~~text
MIT License

Copyright (c) 2014-2017 Buildkite Pty Ltd
Copyright (c) 2023 Michael Fridman


Permission is hereby granted, free of charge, to any person obtaining
a copy of this software and associated documentation files (the
"Software"), to deal in the Software without restriction, including
without limitation the rights to use, copy, modify, merge, publish,
distribute, sublicense, and/or sell copies of the Software, and to
permit persons to whom the Software is furnished to do so, subject to
the following conditions:

The above copyright notice and this permission notice shall be
included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE
LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION
OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION
WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### github.com/philhofer/fwd v1.2.0

`LICENSE.md`

~~~~text
Copyright (c) 2014-2015, Philip Hofer

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### github.com/pkg/errors v0.9.1

`LICENSE`

~~~~text
Copyright (c) 2015, Dave Cheney <dave@cheney.net>
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### github.com/pressly/goose/v3 v3.30.2

`LICENSE`

~~~~text
MIT License

Original work Copyright (c) 2012 Liam Staskawicz
Modified work Copyright (c) 2016 Vojtech Vitek
Modified work Copyright (c) 2021 Michael Fridman, Vojtech Vitek

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec

`LICENSE`

~~~~text
Copyright (c) 2012 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### github.com/tinylib/msgp v1.6.3

`LICENSE`

~~~~text
Copyright (c) 2014 Philip Hofer
Portions Copyright (c) 2009 The Go Authors (license at http://golang.org) where indicated

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### github.com/tus/tusd/v2 v2.10.4

`LICENSE.txt`

~~~~text
Copyright (c) 2013-2017 Transloadit Ltd and Contributors

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies
of the Software, and to permit persons to whom the Software is furnished to do
so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
~~~~

### github.com/zeebo/xxh3 v1.1.0

`LICENSE`

~~~~text
BSD 2-Clause License

Copyright (c) 2012-2014, Yann Collet
Copyright (c) 2019, Jeff Wendling
All rights reserved.

xxHash Library

Redistribution and use in source and binary forms, with or without modification,
are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice, this
  list of conditions and the following disclaimer in the documentation and/or
  other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### go.uber.org/multierr v1.11.0

`LICENSE.txt`

~~~~text
Copyright (c) 2017-2021 Uber Technologies, Inc.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
~~~~

### golang.org/x/crypto v0.60.0

`LICENSE`: same text as Go standard library see apps/server/go.mod.

### golang.org/x/exp v0.0.0-20261109185158-a52e3aef5920

`LICENSE`: same text as Go standard library see apps/server/go.mod.

### golang.org/x/image v0.48.0

`LICENSE`: same text as Go standard library see apps/server/go.mod.

### golang.org/x/sync v0.25.0

`LICENSE`: same text as Go standard library see apps/server/go.mod.

### golang.org/x/sys v0.50.0

`LICENSE`: same text as Go standard library see apps/server/go.mod.

### golang.org/x/text v0.44.0

`LICENSE`: same text as Go standard library see apps/server/go.mod.

### lukechampine.com/blake3 v1.5.3

`LICENSE`

~~~~text
The MIT License (MIT)

Copyright (c) 2020 Luke Champine

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
~~~~

### modernc.org/libc v1.80.2

`LICENSE`

~~~~text
Copyright (c) 2017 The Libc Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the names of the authors nor the names of the
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### modernc.org/mathutil v1.7.1

`LICENSE`

~~~~text
Copyright (c) 2014 The mathutil Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the names of the authors nor the names of the
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### modernc.org/memory v1.12.1

`LICENSE`

~~~~text
Copyright (c) 2017 The Memory Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the names of the authors nor the names of the
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

`LICENSE-GO`

~~~~text
Copyright (c) 2009 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

`LICENSE-MMAP-GO`

~~~~text
Copyright (c) 2011, Evan Shaw <edsrzf@gmail.com>
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:
    * Redistributions of source code must retain the above copyright
      notice, this list of conditions and the following disclaimer.
    * Redistributions in binary form must reproduce the above copyright
      notice, this list of conditions and the following disclaimer in the
      documentation and/or other materials provided with the distribution.
    * Neither the name of the copyright holder nor the
      names of its contributors may be used to endorse or promote products
      derived from this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL <COPYRIGHT HOLDER> BE LIABLE FOR ANY
DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND
ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### modernc.org/sqlite v1.64.0

`LICENSE`

~~~~text
Copyright (c) 2017 The Sqlite Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice,
this list of conditions and the following disclaimer in the documentation
and/or other materials provided with the distribution.

3. Neither the name of the copyright holder nor the names of its contributors
may be used to endorse or promote products derived from this software without
specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

`LICENSE-SQLITE`

~~~~text
SQLite Is Public Domain

All of the code and documentation in SQLite has been dedicated to the public
domain by the authors. All code authors, and representatives of the companies
they work for, have signed affidavits dedicating their contributions to the
public domain and originals of those signed affidavits are stored in a firesafe
at the main offices of Hwaci. Anyone is free to copy, modify, publish, use,
compile, sell, or distribute the original SQLite code, either in source code
form or as a compiled binary, for any purpose, commercial or non-commercial,
and by any means.

The previous paragraph applies to the deliverable code and documentation in
SQLite - those parts of the SQLite library that you actually bundle and ship
with a larger application. Some scripts used as part of the build process (for
example the "configure" scripts generated by autoconf) might fall under other
open-source licenses. Nothing from these build scripts ever reaches the final
deliverable SQLite library, however, and so the licenses associated with those
scripts should not be a factor in assessing your rights to copy and use the
SQLite library.

All of the deliverable code in SQLite has been written from scratch. No code
has been taken from other projects or from the open internet. Every line of
code can be traced back to its original author, and all of those authors have
public domain dedications on file. So the SQLite code base is clean and is
uncontaminated with licensed code from other projects.
~~~~

`LICENSE-SQLITE_VEC`

~~~~text
MIT License

Copyright (c) 2024 Alex Garcia

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
~~~~

### @babel/helper-string-parser 7.29.17

`LICENSE`

~~~~text
MIT License

Copyright (c) 2014-present Sebastian McKenzie and other contributors

Permission is hereby granted, free of charge, to any person obtaining
a copy of this software and associated documentation files (the
"Software"), to deal in the Software without restriction, including
without limitation the rights to use, copy, modify, merge, publish,
distribute, sublicense, and/or sell copies of the Software, and to
permit persons to whom the Software is furnished to do so, subject to
the following conditions:

The above copyright notice and this permission notice shall be
included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE
LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION
OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION
WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### @babel/helper-validator-identifier 7.29.17

`LICENSE`: same text as @babel/helper-string-parser 7.29.17.

### @babel/parser 7.29.17

`LICENSE`

~~~~text
Copyright (C) 2012-2014 by various contributors (see AUTHORS)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
~~~~

### @babel/types 7.29.17

`LICENSE`: same text as @babel/helper-string-parser 7.29.17.

### @jridgewell/sourcemap-codec 1.6.0

`LICENSE`

~~~~text
Copyright 2024 Justin Ridgewell <justin@ridgewell.name>

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
~~~~

### @vue/compiler-core 3.5.47

`LICENSE`

~~~~text
The MIT License (MIT)

Copyright (c) 2018-present, Yuxi (Evan) You

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
~~~~

### @vue/compiler-dom 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### @vue/compiler-sfc 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### @vue/compiler-ssr 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### @vue/reactivity 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### @vue/runtime-core 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### @vue/runtime-dom 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### @vue/server-renderer 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### @vue/shared 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.

### csstype 3.2.4

`LICENSE`

~~~~text
Copyright (c) 2017-2018 Fredrik Nicol

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
~~~~

### entities 7.0.1

`LICENSE`

~~~~text
Copyright (c) Felix Böhm
All rights reserved.

Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:

Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.

Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.

THIS IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS,
EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### estree-walker 2.0.2

`LICENSE`

~~~~text
Copyright (c) 2015-20 [these people](https://github.com/Rich-Harris/estree-walker/graphs/contributors)

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### magic-string 0.30.21

`LICENSE`

~~~~text
Copyright 2018 Rich Harris

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### nanoid 3.3.20

`LICENSE`

~~~~text
The MIT License (MIT)

Copyright 2017 Andrey Sitnik <andrey@sitnik.ru>

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### picocolors 1.1.1

`LICENSE`

~~~~text
ISC License

Copyright (c) 2021-2024 Oleksii Raspopov, Kostiantyn Denysov, Anton Verinov

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
~~~~

### postcss 8.5.34

`LICENSE`

~~~~text
The MIT License (MIT)

Copyright 2013 Andrey Sitnik <andrey@sitnik.es>

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
~~~~

### qrcode-generator 2.0.4

No licence file in the package; licence declared in its metadata: MIT.

### source-map-js 1.3.0

`LICENSE`

~~~~text
Copyright (c) 2009-2011, Mozilla Foundation and contributors
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

* Neither the names of the Mozilla Foundation nor the names of project
  contributors may be used to endorse or promote products derived from this
  software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
~~~~

### vue 3.5.47

`LICENSE`: same text as @vue/compiler-core 3.5.47.
