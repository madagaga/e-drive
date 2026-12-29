//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/node.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'list_nodes200_response.g.dart';

/// ListNodes200Response
///
/// Properties:
/// * [path] 
/// * [items] 
/// * [spaceStatus] - Status of the space after the listing was prepared.
/// * [refreshed] - True when the folder was reconciled with the disk before listing.
@BuiltValue()
abstract class ListNodes200Response implements Built<ListNodes200Response, ListNodes200ResponseBuilder> {
  @BuiltValueField(wireName: r'path')
  String get path;

  @BuiltValueField(wireName: r'items')
  BuiltList<Node> get items;

  /// Status of the space after the listing was prepared.
  @BuiltValueField(wireName: r'space_status')
  ListNodes200ResponseSpaceStatusEnum get spaceStatus;
  // enum spaceStatusEnum {  active,  suspended,  offline,  };

  /// True when the folder was reconciled with the disk before listing.
  @BuiltValueField(wireName: r'refreshed')
  bool get refreshed;

  ListNodes200Response._();

  factory ListNodes200Response([void updates(ListNodes200ResponseBuilder b)]) = _$ListNodes200Response;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ListNodes200ResponseBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ListNodes200Response> get serializer => _$ListNodes200ResponseSerializer();
}

class _$ListNodes200ResponseSerializer implements PrimitiveSerializer<ListNodes200Response> {
  @override
  final Iterable<Type> types = const [ListNodes200Response, _$ListNodes200Response];

  @override
  final String wireName = r'ListNodes200Response';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ListNodes200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'path';
    yield serializers.serialize(
      object.path,
      specifiedType: const FullType(String),
    );
    yield r'items';
    yield serializers.serialize(
      object.items,
      specifiedType: const FullType(BuiltList, [FullType(Node)]),
    );
    yield r'space_status';
    yield serializers.serialize(
      object.spaceStatus,
      specifiedType: const FullType(ListNodes200ResponseSpaceStatusEnum),
    );
    yield r'refreshed';
    yield serializers.serialize(
      object.refreshed,
      specifiedType: const FullType(bool),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    ListNodes200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ListNodes200ResponseBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.path = valueDes;
          break;
        case r'items':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(Node)]),
          ) as BuiltList<Node>;
          result.items.replace(valueDes);
          break;
        case r'space_status':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(ListNodes200ResponseSpaceStatusEnum),
          ) as ListNodes200ResponseSpaceStatusEnum;
          result.spaceStatus = valueDes;
          break;
        case r'refreshed':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.refreshed = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  ListNodes200Response deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ListNodes200ResponseBuilder();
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

class ListNodes200ResponseSpaceStatusEnum extends EnumClass {

  /// Status of the space after the listing was prepared.
  @BuiltValueEnumConst(wireName: r'active')
  static const ListNodes200ResponseSpaceStatusEnum active = _$listNodes200ResponseSpaceStatusEnum_active;
  /// Status of the space after the listing was prepared.
  @BuiltValueEnumConst(wireName: r'suspended')
  static const ListNodes200ResponseSpaceStatusEnum suspended = _$listNodes200ResponseSpaceStatusEnum_suspended;
  /// Status of the space after the listing was prepared.
  @BuiltValueEnumConst(wireName: r'offline')
  static const ListNodes200ResponseSpaceStatusEnum offline = _$listNodes200ResponseSpaceStatusEnum_offline;

  static Serializer<ListNodes200ResponseSpaceStatusEnum> get serializer => _$listNodes200ResponseSpaceStatusEnumSerializer;

  const ListNodes200ResponseSpaceStatusEnum._(String name): super(name);

  static BuiltSet<ListNodes200ResponseSpaceStatusEnum> get values => _$listNodes200ResponseSpaceStatusEnumValues;
  static ListNodes200ResponseSpaceStatusEnum valueOf(String name) => _$listNodes200ResponseSpaceStatusEnumValueOf(name);
}

