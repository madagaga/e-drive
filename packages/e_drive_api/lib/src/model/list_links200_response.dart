//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/share_link.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'list_links200_response.g.dart';

/// ListLinks200Response
///
/// Properties:
/// * [items] 
/// * [maxDays] - Longest validity of a link (`EDRIVE_LINK_MAX_DAYS`).
@BuiltValue()
abstract class ListLinks200Response implements Built<ListLinks200Response, ListLinks200ResponseBuilder> {
  @BuiltValueField(wireName: r'items')
  BuiltList<ShareLink> get items;

  /// Longest validity of a link (`EDRIVE_LINK_MAX_DAYS`).
  @BuiltValueField(wireName: r'max_days')
  int get maxDays;

  ListLinks200Response._();

  factory ListLinks200Response([void updates(ListLinks200ResponseBuilder b)]) = _$ListLinks200Response;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ListLinks200ResponseBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ListLinks200Response> get serializer => _$ListLinks200ResponseSerializer();
}

class _$ListLinks200ResponseSerializer implements PrimitiveSerializer<ListLinks200Response> {
  @override
  final Iterable<Type> types = const [ListLinks200Response, _$ListLinks200Response];

  @override
  final String wireName = r'ListLinks200Response';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ListLinks200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'items';
    yield serializers.serialize(
      object.items,
      specifiedType: const FullType(BuiltList, [FullType(ShareLink)]),
    );
    yield r'max_days';
    yield serializers.serialize(
      object.maxDays,
      specifiedType: const FullType(int),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    ListLinks200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ListLinks200ResponseBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'items':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(ShareLink)]),
          ) as BuiltList<ShareLink>;
          result.items.replace(valueDes);
          break;
        case r'max_days':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.maxDays = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  ListLinks200Response deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ListLinks200ResponseBuilder();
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

