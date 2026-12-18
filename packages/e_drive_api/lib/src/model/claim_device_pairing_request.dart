//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'claim_device_pairing_request.g.dart';

/// ClaimDevicePairingRequest
///
/// Properties:
/// * [code] 
/// * [name] - Device name shown to the owner.
/// * [platform] - Lowercase identifier such as `android` or `ios` (letters, digits, `-`, `_`; 16 at most).
@BuiltValue()
abstract class ClaimDevicePairingRequest implements Built<ClaimDevicePairingRequest, ClaimDevicePairingRequestBuilder> {
  @BuiltValueField(wireName: r'code')
  String get code;

  /// Device name shown to the owner.
  @BuiltValueField(wireName: r'name')
  String get name;

  /// Lowercase identifier such as `android` or `ios` (letters, digits, `-`, `_`; 16 at most).
  @BuiltValueField(wireName: r'platform')
  String get platform;

  ClaimDevicePairingRequest._();

  factory ClaimDevicePairingRequest([void updates(ClaimDevicePairingRequestBuilder b)]) = _$ClaimDevicePairingRequest;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ClaimDevicePairingRequestBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ClaimDevicePairingRequest> get serializer => _$ClaimDevicePairingRequestSerializer();
}

class _$ClaimDevicePairingRequestSerializer implements PrimitiveSerializer<ClaimDevicePairingRequest> {
  @override
  final Iterable<Type> types = const [ClaimDevicePairingRequest, _$ClaimDevicePairingRequest];

  @override
  final String wireName = r'ClaimDevicePairingRequest';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ClaimDevicePairingRequest object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'code';
    yield serializers.serialize(
      object.code,
      specifiedType: const FullType(String),
    );
    yield r'name';
    yield serializers.serialize(
      object.name,
      specifiedType: const FullType(String),
    );
    yield r'platform';
    yield serializers.serialize(
      object.platform,
      specifiedType: const FullType(String),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    ClaimDevicePairingRequest object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ClaimDevicePairingRequestBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'code':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.code = valueDes;
          break;
        case r'name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.name = valueDes;
          break;
        case r'platform':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.platform = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  ClaimDevicePairingRequest deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ClaimDevicePairingRequestBuilder();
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

