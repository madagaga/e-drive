//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/photo.dart';
import 'package:e_drive_api/src/model/album.dart';
import 'package:e_drive_api/src/model/skipped_space.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'album_view.g.dart';

/// AlbumView
///
/// Properties:
/// * [album] 
/// * [items] 
/// * [skippedSpaces] - Spaces that are not active: their items are missing from `items`.
/// * [coverId] - Node id of the chosen cover; `null` when the cover is the first item.
@BuiltValue()
abstract class AlbumView implements Built<AlbumView, AlbumViewBuilder> {
  @BuiltValueField(wireName: r'album')
  Album get album;

  @BuiltValueField(wireName: r'items')
  BuiltList<Photo> get items;

  /// Spaces that are not active: their items are missing from `items`.
  @BuiltValueField(wireName: r'skipped_spaces')
  BuiltList<SkippedSpace> get skippedSpaces;

  /// Node id of the chosen cover; `null` when the cover is the first item.
  @BuiltValueField(wireName: r'cover_id')
  String? get coverId;

  AlbumView._();

  factory AlbumView([void updates(AlbumViewBuilder b)]) = _$AlbumView;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(AlbumViewBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<AlbumView> get serializer => _$AlbumViewSerializer();
}

class _$AlbumViewSerializer implements PrimitiveSerializer<AlbumView> {
  @override
  final Iterable<Type> types = const [AlbumView, _$AlbumView];

  @override
  final String wireName = r'AlbumView';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    AlbumView object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'album';
    yield serializers.serialize(
      object.album,
      specifiedType: const FullType(Album),
    );
    yield r'items';
    yield serializers.serialize(
      object.items,
      specifiedType: const FullType(BuiltList, [FullType(Photo)]),
    );
    yield r'skipped_spaces';
    yield serializers.serialize(
      object.skippedSpaces,
      specifiedType: const FullType(BuiltList, [FullType(SkippedSpace)]),
    );
    yield r'cover_id';
    yield object.coverId == null ? null : serializers.serialize(
      object.coverId,
      specifiedType: const FullType.nullable(String),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    AlbumView object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required AlbumViewBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'album':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(Album),
          ) as Album;
          result.album.replace(valueDes);
          break;
        case r'items':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(Photo)]),
          ) as BuiltList<Photo>;
          result.items.replace(valueDes);
          break;
        case r'skipped_spaces':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(SkippedSpace)]),
          ) as BuiltList<SkippedSpace>;
          result.skippedSpaces.replace(valueDes);
          break;
        case r'cover_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.coverId = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  AlbumView deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = AlbumViewBuilder();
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

