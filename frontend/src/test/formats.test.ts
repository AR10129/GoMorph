import { describe, expect, it } from 'vitest';
import { convertedName, detectFormat, getOutputFormats, isVideo } from '../lib/formats';

describe('detectFormat', () => {
  it.each([
    ['photo.PNG', 'png'],
    ['photo.jpeg', 'jpg'],
    ['backup.tar.gz', 'tar.gz'],
    ['backup.tgz', 'tar.gz'],
    ['log.gz', 'gz'],
    ['my.report.v2.docx', 'docx'],
    ['README', ''],
  ])('%s -> %s', (name, format) => {
    expect(detectFormat(name)).toBe(format);
  });
});

describe('getOutputFormats', () => {
  it('stays in the same category and leaves out the current format', () => {
    expect(getOutputFormats('a.jpeg')).toEqual(['png', 'webp', 'gif', 'pdf']);
  });

  it('never offers formats that cannot be created', () => {
    expect(getOutputFormats('a.zip')).not.toContain('rar');
    expect(getOutputFormats('a.png')).not.toContain('svg');
  });

  it('returns nothing for unsupported files', () => {
    expect(getOutputFormats('setup.exe')).toEqual([]);
    expect(getOutputFormats('README')).toEqual([]);
  });
});

describe('isVideo', () => {
  it.each([
    ['clip.MP4', true],
    ['clip.mkv', true],
    ['song.mp3', false],
    ['photo.gif', false],
  ])('%s -> %s', (name, expected) => {
    expect(isVideo(name)).toBe(expected);
  });
});

describe('convertedName', () => {
  it.each([
    ['photo.jpeg', 'png', 'photo.png'],
    ['backup.tgz', 'zip', 'backup.zip'],
    ['backup.tar.gz', 'zip', 'backup.zip'],
    ['my.report.v2.pdf', 'docx', 'my.report.v2.docx'],
    ['.pdf', 'txt', 'file.txt'],
  ])('%s to %s is %s', (name, format, expected) => {
    expect(convertedName(name, format)).toBe(expected);
  });
});
