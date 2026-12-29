//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'file_kind.g.dart';

class FileKind extends EnumClass {

  @BuiltValueEnumConst(wireName: r'images')
  static const FileKind images = _$images;
  @BuiltValueEnumConst(wireName: r'videos')
  static const FileKind videos = _$videos;
  @BuiltValueEnumConst(wireName: r'documents')
  static const FileKind documents = _$documents;
  @BuiltValueEnumConst(wireName: r'audio')
  static const FileKind audio = _$audio;
  @BuiltValueEnumConst(wireName: r'archives')
  static const FileKind archives = _$archives;
  @BuiltValueEnumConst(wireName: r'other')
  static const FileKind other = _$other;

  static Serializer<FileKind> get serializer => _$fileKindSerializer;

  const FileKind._(String name): super(name);

  static BuiltSet<FileKind> get values => _$values;
  static FileKind valueOf(String name) => _$valueOf(name);
}

/// Optionally, enum_class can generate a mixin to go with your enum for use
/// with Angular. It exposes your enum constants as getters. So, if you mix it
/// in to your Dart component class, the values become available to the
/// corresponding Angular template.
///
/// Trigger mixin generation by writing a line like this one next to your enum.
abstract class FileKindMixin = Object with _$FileKindMixin;

