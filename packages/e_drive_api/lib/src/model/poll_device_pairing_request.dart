//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'poll_device_pairing_request.g.dart';

/// PollDevicePairingRequest
///
/// Properties:
/// * [pollToken] 
@BuiltValue()
abstract class PollDevicePairingRequest implements Built<PollDevicePairingRequest, PollDevicePairingRequestBuilder> {
  @BuiltValueField(wireName: r'poll_token')
  String get pollToken;

  PollDevicePairingRequest._();

  factory PollDevicePairingRequest([void updates(PollDevicePairingRequestBuilder b)]) = _$PollDevicePairingRequest;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(PollDevicePairingRequestBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<PollDevicePairingRequest> get serializer => _$PollDevicePairingRequestSerializer();
}

class _$PollDevicePairingRequestSerializer implements PrimitiveSerializer<PollDevicePairingRequest> {
  @override
  final Iterable<Type> types = const [PollDevicePairingRequest, _$PollDevicePairingRequest];

  @override
  final String wireName = r'PollDevicePairingRequest';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    PollDevicePairingRequest object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'poll_token';
    yield serializers.serialize(
      object.pollToken,
      specifiedType: const FullType(String),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    PollDevicePairingRequest object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required PollDevicePairingRequestBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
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
  PollDevicePairingRequest deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = PollDevicePairingRequestBuilder();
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

