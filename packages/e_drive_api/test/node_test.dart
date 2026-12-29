import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for Node
void main() {
  final instance = NodeBuilder();
  // TODO add properties to the builder and call build()

  group(Node, () {
    // String id
    test('to test the property `id`', () async {
      // TODO
    });

    // String name
    test('to test the property `name`', () async {
      // TODO
    });

    // String path
    test('to test the property `path`', () async {
      // TODO
    });

    // String kind
    test('to test the property `kind`', () async {
      // TODO
    });

    // int size
    test('to test the property `size`', () async {
      // TODO
    });

    // DateTime mtime
    test('to test the property `mtime`', () async {
      // TODO
    });

    // Whether the node is a favourite. Accurate in folder listings, search results and the favourites list; the responses of mutations (create folder, move, restore) always report `false`. 
    // bool favorite
    test('to test the property `favorite`', () async {
      // TODO
    });

    // True on a node flagged as hidden or named with a leading dot. Only reported by `listNodes` with `include_hidden=true`; absent (false) everywhere else. 
    // bool hidden
    test('to test the property `hidden`', () async {
      // TODO
    });

    // Media media
    test('to test the property `media`', () async {
      // TODO
    });

  });
}
