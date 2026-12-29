//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/photo.dart';
import 'package:e_drive_api/src/model/skipped_space.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'photos_page.g.dart';

/// PhotosPage
///
/// Properties:
/// * [items] 
/// * [nextCursor] - Pass it as `cursor` to get the next page; `null` on the last page.
/// * [skippedSpaces] 
@BuiltValue()
abstract class PhotosPage implements Built<PhotosPage, PhotosPageBuilder> {
  @BuiltValueField(wireName: r'items')
  BuiltList<Photo> get items;

  /// Pass it as `cursor` to get the next page; `null` on the last page.
  @BuiltValueField(wireName: r'next_cursor')
  String? get nextCursor;

  @BuiltValueField(wireName: r'skipped_spaces')
  BuiltList<SkippedSpace> get skippedSpaces;

  PhotosPage._();

  factory PhotosPage([void updates(PhotosPageBuilder b)]) = _$PhotosPage;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(PhotosPageBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<PhotosPage> get serializer => _$PhotosPageSerializer();
}

class _$PhotosPageSerializer implements PrimitiveSerializer<PhotosPage> {
  @override
  final Iterable<Type> types = const [PhotosPage, _$PhotosPage];

  @override
  final String wireName = r'PhotosPage';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    PhotosPage object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'items';
    yield serializers.serialize(
      object.items,
      specifiedType: const FullType(BuiltList, [FullType(Photo)]),
    );
    yield r'next_cursor';
    yield object.nextCursor == null ? null : serializers.serialize(
      object.nextCursor,
      specifiedType: const FullType.nullable(String),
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
    PhotosPage object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required PhotosPageBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'items':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(Photo)]),
          ) as BuiltList<Photo>;
          result.items.replace(valueDes);
          break;
        case r'next_cursor':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.nextCursor = valueDes;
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
  PhotosPage deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = PhotosPageBuilder();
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

