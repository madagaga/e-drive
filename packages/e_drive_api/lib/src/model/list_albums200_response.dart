//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/album.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'list_albums200_response.g.dart';

/// ListAlbums200Response
///
/// Properties:
/// * [items] 
@BuiltValue()
abstract class ListAlbums200Response implements Built<ListAlbums200Response, ListAlbums200ResponseBuilder> {
  @BuiltValueField(wireName: r'items')
  BuiltList<Album> get items;

  ListAlbums200Response._();

  factory ListAlbums200Response([void updates(ListAlbums200ResponseBuilder b)]) = _$ListAlbums200Response;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ListAlbums200ResponseBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ListAlbums200Response> get serializer => _$ListAlbums200ResponseSerializer();
}

class _$ListAlbums200ResponseSerializer implements PrimitiveSerializer<ListAlbums200Response> {
  @override
  final Iterable<Type> types = const [ListAlbums200Response, _$ListAlbums200Response];

  @override
  final String wireName = r'ListAlbums200Response';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ListAlbums200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'items';
    yield serializers.serialize(
      object.items,
      specifiedType: const FullType(BuiltList, [FullType(Album)]),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    ListAlbums200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ListAlbums200ResponseBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'items':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(Album)]),
          ) as BuiltList<Album>;
          result.items.replace(valueDes);
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  ListAlbums200Response deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ListAlbums200ResponseBuilder();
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

