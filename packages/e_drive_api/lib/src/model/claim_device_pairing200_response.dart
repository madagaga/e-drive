//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'claim_device_pairing200_response.g.dart';

/// ClaimDevicePairing200Response
///
/// Properties:
/// * [pairingId] 
/// * [pollToken] - Secret that identifies the pairing for `pollDevicePairing`.
@BuiltValue()
abstract class ClaimDevicePairing200Response implements Built<ClaimDevicePairing200Response, ClaimDevicePairing200ResponseBuilder> {
  @BuiltValueField(wireName: r'pairing_id')
  String get pairingId;

  /// Secret that identifies the pairing for `pollDevicePairing`.
  @BuiltValueField(wireName: r'poll_token')
  String get pollToken;

  ClaimDevicePairing200Response._();

  factory ClaimDevicePairing200Response([void updates(ClaimDevicePairing200ResponseBuilder b)]) = _$ClaimDevicePairing200Response;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ClaimDevicePairing200ResponseBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ClaimDevicePairing200Response> get serializer => _$ClaimDevicePairing200ResponseSerializer();
}

class _$ClaimDevicePairing200ResponseSerializer implements PrimitiveSerializer<ClaimDevicePairing200Response> {
  @override
  final Iterable<Type> types = const [ClaimDevicePairing200Response, _$ClaimDevicePairing200Response];

  @override
  final String wireName = r'ClaimDevicePairing200Response';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ClaimDevicePairing200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'pairing_id';
    yield serializers.serialize(
      object.pairingId,
      specifiedType: const FullType(String),
    );
    yield r'poll_token';
    yield serializers.serialize(
      object.pollToken,
      specifiedType: const FullType(String),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    ClaimDevicePairing200Response object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ClaimDevicePairing200ResponseBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'pairing_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.pairingId = valueDes;
          break;
        case r'poll_token':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.pollToken = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  ClaimDevicePairing200Response deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ClaimDevicePairing200ResponseBuilder();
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

