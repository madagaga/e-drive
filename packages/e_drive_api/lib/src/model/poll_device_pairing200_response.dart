//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'poll_device_pairing200_response.g.dart';

/// PollDevicePairing200Response
///
/// Properties:
/// * [state] 
/// * [token] 
/// * [deviceId] 
@BuiltValue()
abstract class PollDevicePairing200Response implements Built<PollDevicePairing200Response, PollDevicePairing200ResponseBuilder> {
  @BuiltValueField(wireName: r'state')
  PollDevicePairing200ResponseStateEnum get state;
  // enum stateEnum {  claimed,  approved,  denied,  expired,  collected,  };

  @BuiltValueField(wireName: r'token')
  String? get token;

  @BuiltValueField(wireName: r'device_id')
  String? get deviceId;

  PollDevicePairing200Response._();

  factory PollDevicePairing200Response([void updates(PollDevicePairing200ResponseBuilder b)]) = _$PollDevicePairing200Response;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(PollDevicePairing200ResponseBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<PollDevicePairing200Response> get serializer => _$PollDevicePairing200ResponseSerializer();
}

class _$PollDevicePairing200ResponseSerializer implements PrimitiveSerializer<PollDevicePairing200Response> {
  @override
  final Iterable<Type> types = const [PollDevicePairing200Response, _$PollDevicePairing200Response];

  @override
  final String wireName = r'PollDevicePairing200Response';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    PollDevicePairing200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'state';
    yield serializers.serialize(
      object.state,
      specifiedType: const FullType(PollDevicePairing200ResponseStateEnum),
    );
    if (object.token != null) {
      yield r'token';
      yield serializers.serialize(
        object.token,
        specifiedType: const FullType(String),
      );
    }
    if (object.deviceId != null) {
      yield r'device_id';
      yield serializers.serialize(
        object.deviceId,
        specifiedType: const FullType(String),
      );
    }
  }

  @override
  Object serialize(
    Serializers serializers,
    PollDevicePairing200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required PollDevicePairing200ResponseBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'state':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(PollDevicePairing200ResponseStateEnum),
          ) as PollDevicePairing200ResponseStateEnum;
          result.state = valueDes;
          break;
        case r'token':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.token = valueDes;
          break;
        case r'device_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.deviceId = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  PollDevicePairing200Response deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = PollDevicePairing200ResponseBuilder();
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

class PollDevicePairing200ResponseStateEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'claimed')
  static const PollDevicePairing200ResponseStateEnum claimed = _$pollDevicePairing200ResponseStateEnum_claimed;
  @BuiltValueEnumConst(wireName: r'approved')
  static const PollDevicePairing200ResponseStateEnum approved = _$pollDevicePairing200ResponseStateEnum_approved;
  @BuiltValueEnumConst(wireName: r'denied')
  static const PollDevicePairing200ResponseStateEnum denied = _$pollDevicePairing200ResponseStateEnum_denied;
  @BuiltValueEnumConst(wireName: r'expired')
  static const PollDevicePairing200ResponseStateEnum expired = _$pollDevicePairing200ResponseStateEnum_expired;
  @BuiltValueEnumConst(wireName: r'collected')
  static const PollDevicePairing200ResponseStateEnum collected = _$pollDevicePairing200ResponseStateEnum_collected;

  static Serializer<PollDevicePairing200ResponseStateEnum> get serializer => _$pollDevicePairing200ResponseStateEnumSerializer;

  const PollDevicePairing200ResponseStateEnum._(String name): super(name);

  static BuiltSet<PollDevicePairing200ResponseStateEnum> get values => _$pollDevicePairing200ResponseStateEnumValues;
  static PollDevicePairing200ResponseStateEnum valueOf(String name) => _$pollDevicePairing200ResponseStateEnumValueOf(name);
}

