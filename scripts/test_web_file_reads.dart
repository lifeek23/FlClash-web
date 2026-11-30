// Browser regression probe for the actual Web file and editor adapters.
import 'dart:async';
import 'dart:convert';
import 'dart:js_interop';

import 'lib/dart_io.dart';
import 'lib/vfs.dart';
import 'lib/rust_api_editor.dart';

@JS('window.probeDone')
external set done(JSString value);
@JS('window.resetReads')
external void resetReads();
@JS('window.readSizes')
external JSString readSizes();
@JS('window.changeRemote')
external void changeRemote(JSString path);
@JS('window.syncReadCount')
external JSNumber get syncReads;
void expect(bool value, String label) {
  if (!value) throw StateError(label);
}

List<int> sizes() => (jsonDecode(readSizes().toDart) as List).cast<int>();
Future<void> main() async {
  final passed = <String>[];
  try {
    final fs = WebFileSystem.instance;
    await fs.initialize();
    const path = '/data/profiles/providers/1/rules/large';
    resetReads();
    final head = await File(path)
        .openRead(0, 512)
        .fold<List<int>>([], (a, b) => a..addAll(b));
    expect(head.length == 512 && sizes().single == 512, 'header byte range');
    expect(
      fs.stat(path)?.bytes == null,
      'partial response polluted full cache',
    );
    passed.add('512-byte header only');
    final full = await File(path).readAsBytes();
    expect(full.length == 13 * 1024 * 1024, 'full read truncated after header');
    expect(
      fs.stat(path)?.bytes?.length == full.length,
      'full response not cached',
    );
    passed.add('full read after partial');
    changeRemote(path.toJS);
    final changed = await File(path).readAsBytes();
    expect(changed[0] == 42, 'stale remote cache');
    passed.add('remote update invalidates cached bytes');
    resetReads();
    final raf = await File('/data/large2').open();
    expect(sizes().isEmpty, 'open eagerly downloaded data');
    expect((await raf.read(512)).length == 512, 'raf header');
    expect(await raf.readByte() == (512 % 251), 'raf position');
    final target = List<int>.filled(8, 0);
    expect(await raf.readInto(target, 2, 6) == 4, 'raf readInto');
    expect(
      target[0] == 0 &&
          target[1] == 0 &&
          target[2] == 513 % 251 &&
          target[5] == 516 % 251 &&
          target[6] == 0 &&
          target[7] == 0,
      'raf readInto changed bytes outside its selected subrange',
    );
    expect(await raf.position() == 517, 'raf position after readInto');
    expect(sizes().join(',') == '512,1,4', 'raf downloaded extra bytes');
    await raf.setPosition(13 * 1024 * 1024 + 1);
    expect((await raf.read(3)).isEmpty, 'EOF read');
    await raf.close();
    passed.add('lazy random access range reads');
    final pending = File('/data/race').readAsBytes();
    await Future<void>.delayed(const Duration(milliseconds: 5));
    fs.writeBytes('/data/race', [42]);
    await pending;
    expect(
      fs.stat('/data/race')!.bytes!.single == 42,
      'stale in-flight read overwrote local write',
    );
    passed.add('concurrent write protects cache');
    var yielded = false;
    final timer = Timer(const Duration(milliseconds: 1), () => yielded = true);
    final editor = await RopeBridge.openFile(path: '/data/editor');
    timer.cancel();
    expect(yielded, 'editor blocked event loop');
    expect(editor.getText().startsWith('line\n'), 'editor text');
    passed.add('editor asynchronous read');
    expect(
      (await File('/data/lines').readAsLines()).join(',') == 'a,b',
      'asynchronous lines',
    );
    passed.add('asynchronous text/lines');
    expect(syncReads.toDartInt == 0, 'synchronous network reads remain');
    done = jsonEncode({
      'ok': true,
      'passed': passed,
      'syncNetworkReads': syncReads.toDartInt,
    }).toJS;
  } catch (e, st) {
    done = jsonEncode({'ok': false, 'error': '$e', 'stack': '$st'}).toJS;
  }
}
