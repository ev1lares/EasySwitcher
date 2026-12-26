# Third-party data and licenses

## Word-frequency lists (`internal/dict/data/*.txt`)

The English, Russian and Ukrainian word lists with frequencies are derived
from the **wordfreq** project by Robyn Speer.

- Code of wordfreq: Apache License 2.0.
- Data files: may be redistributed under the **Creative Commons
  Attribution-ShareAlike 4.0 International** license (CC BY-SA 4.0,
  https://creativecommons.org/licenses/by-sa/4.0/). The files in
  `internal/dict/data` are a modified extract (only the three languages,
  re-sorted, rounded frequencies) and remain under CC BY-SA 4.0.
- Citation: Robyn Speer. (2022). rspeer/wordfreq: v3.0 (v3.0.2). Zenodo.
  https://doi.org/10.5281/zenodo.7199437
- wordfreq data comes from Wikipedia, subtitles (OPUS OpenSubtitles 2018 and
  SUBTLEX — the SUBTLEX authors must be credited and SUBTLEX is freely
  available data), news (NewsCrawl, GlobalVoices), books (Google Books
  Ngrams), web text (OSCAR), Twitter and Reddit. See the wordfreq README for
  details: https://github.com/rspeer/wordfreq

## Go libraries

- golang.org/x/sys, golang.org/x/image, golang.org/x/text — BSD-3-Clause
  (The Go Authors).
- Go fonts (golang.org/x/image/font/gofont) — BSD-style license, Bigelow &
  Holmes / The Go Authors.
