//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/skipped_space.dart';
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/recent_group.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'recent_files.g.dart';

/// RecentFiles
///
/// Properties:
/// * [groups] 
/// * [skippedSpaces] 
@BuiltValue()
abstract class RecentFiles implements Built<RecentFiles, RecentFilesBuilder> {
  @BuiltValueField(wireName: r'groups')
  BuiltList<RecentGroup> get groups;

  @BuiltValueField(wireName: r'skipped_spaces')
  BuiltList<SkippedSpace> get skippedSpaces;

  RecentFiles._();

  factory RecentFiles([void updates(RecentFilesBuilder b)]) = _$RecentFiles;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(RecentFilesBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<RecentFiles> get serializer => _$RecentFilesSerializer();
}

class _$RecentFilesSerializer implements PrimitiveSerializer<RecentFiles> {
  @override
  final Iterable<Type> types = const [RecentFiles, _$RecentFiles];

  @override
  final String wireName = r'RecentFiles';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    RecentFiles object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'groups';
    yield serializers.serialize(
      object.groups,
      specifiedType: const FullType(BuiltList, [FullType(RecentGroup)]),
    );
    yield r'skipped_spaces';
    yield serializers.serialize(
      object.skippedSpaces,
      specifiedType: const FullType(BuiltList, [FullType(SkippedSpace)]),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    RecentFiles object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required RecentFilesBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'groups':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(RecentGroup)]),
          ) as BuiltList<RecentGroup>;
          result.groups.replace(valueDes);
          break;
        case r'skipped_spaces':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(SkippedSpace)]),
          ) as BuiltList<SkippedSpace>;
          result.skippedSpaces.replace(valueDes);
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  RecentFiles deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = RecentFilesBuilder();
    final serializedList = (serialized as Iterable<Object?>).toList();
    final unhandled = <Object?>[];
    _deserializeProperties(
      serializers,
      serialized,
      specifiedType: specifiedType,
      serializedList: serializedList,
      unhandled: unhandled,
      result: result,
    );
    return result.build();
  }
}

