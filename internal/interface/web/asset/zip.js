'use strict';

/*
 * Several files as one: a ZIP archive, put together in the page out of files it has
 * fetched. They are kept as they are, because a picture, a PDF or an office document is
 * compressed already.
 */

/** What CRC-32 makes of each byte by itself. */
const CRC_OF_BYTES = Uint32Array.from({ length: 256 }, (_, byte) => {
  let sum = byte;

  for (let bit = 0; bit < 8; bit += 1) sum = sum & 1 ? (sum >>> 1) ^ 0xEDB88320 : sum >>> 1;

  return sum;
});

/** The sum an archive holds a file to, its CRC-32. */
function crcOf(bytes) {
  let sum = 0xFFFFFFFF;

  for (const byte of bytes) sum = CRC_OF_BYTES[(sum ^ byte) & 0xFF] ^ (sum >>> 8);

  return ~sum >>> 0;
}

/** Numbers as an archive holds them, the lowest byte first, each given with how many bytes it takes. */
function littleEndian(...numbers) {
  return Uint8Array.from(numbers.flatMap(([number, bytes]) =>
    Array.from({ length: bytes }, (_, place) => (number >>> (8 * place)) & 0xFF)));
}

/** A moment as an archive holds it, to the minute: what the reader's calendar and clock said. */
function archiveMoment(moment) {
  const { day, time } = dayAndTimeIn(moment, readerZone());
  const [year, month, date, hour, minute] = `${day}-${time}`.split(/[-:]/).map(Number);

  return ((year - 1980) << 25 | month << 21 | date << 16 | hour << 11 | minute << 5) >>> 0;
}

/**
 * The names files go by in one folder: a sign Windows takes in no name is an underscore
 * there, and of names that differ in nothing but their case every further one is numbered.
 */
function namesInAFolder(names) {
  const taken = new Set();

  return names.map((name) => {
    const [, stem, ending = ''] = /^(.+?)(\.[^.]*)?$/s.exec(name.replace(/[\\/:*?"<>|]/g, '_'));
    let free = stem + ending;

    for (let n = 2; taken.has(free.toLowerCase()); n += 1) free = `${stem} (${n})${ending}`;
    taken.add(free.toLowerCase());

    return free;
  });
}

/**
 * Puts files into one archive, each given with its name, its content as a blob and the
 * moment it came. An archive of this kind holds less than four gigabytes, which is two
 * hundred of the largest files a ticket takes.
 */
async function archiveOf(files) {
  const names = namesInAFolder(files.map((file) => file.name));
  const parts = [];
  const directory = [];
  let at = 0;

  for (const [place, { content, came }] of files.entries()) {
    const name = new TextEncoder().encode(names[place]);

    // What is said of a file in front of it and again in the directory at the end: the
    // version it takes to read, that its name is UTF-8, that it is not compressed, when it
    // came, its sum, its size as it is kept and as it is, and how long its name is.
    const said = littleEndian([20, 2], [0x0800, 2], [0, 2], [archiveMoment(came), 4],
      [crcOf(new Uint8Array(await content.arrayBuffer())), 4], [content.size, 4], [content.size, 4], [name.length, 2], [0, 2]);

    directory.push(littleEndian([0x02014B50, 4], [20, 2]), said, littleEndian([0, 2], [0, 2], [0, 2], [0, 4], [at, 4]), name);
    parts.push(littleEndian([0x04034B50, 4]), said, name, content);
    at += 4 + said.length + name.length + content.size;
  }

  const long = directory.reduce((sum, part) => sum + part.length, 0);

  return new Blob([...parts, ...directory,
    littleEndian([0x06054B50, 4], [0, 2], [0, 2], [files.length, 2], [files.length, 2], [long, 4], [at, 4], [0, 2])],
  { type: 'application/zip' });
}
