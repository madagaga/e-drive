//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/space.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'list_spaces200_response.g.dart';

/// ListSpaces200Response
///
/// Properties:
/// * [items] 
@BuiltValue()
abstract class ListSpaces200Response implements Built<ListSpaces200Response, ListSpaces200ResponseBuilder> {
  @BuiltValueField(wireName: r'items')
  BuiltList<Space> get items;

  ListSpaces200Response._();

  factory ListSpaces200Response([void updates(ListSpaces200ResponseBuilder b)]) = _$ListSpaces200Response;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ListSpaces200ResponseBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ListSpaces200Response> get serializer => _$ListSpaces200ResponseSerializer();
}

class _$ListSpaces200ResponseSerializer implements PrimitiveSerializer<ListSpaces200Response> {
  @override
  final Iterable<Type> types = const [ListSpaces200Response, _$ListSpaces200Response];

  @override
  final String wireName = r'ListSpaces200Response';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ListSpaces200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'items';
    yield serializers.serialize(
      object.items,
      specifiedType: const FullType(BuiltList, [FullType(Space)]),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    ListSpaces200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ListSpaces200ResponseBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'items':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(Space)]),
          ) as BuiltList<Space>;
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
  ListSpaces200Response deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ListSpaces200ResponseBuilder();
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

