//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'space_capacity.g.dart';

/// SpaceCapacity
///
/// Properties:
/// * [totalBytes] 
/// * [freeBytes] - Space available to the server.
@BuiltValue()
abstract class SpaceCapacity implements Built<SpaceCapacity, SpaceCapacityBuilder> {
  @BuiltValueField(wireName: r'total_bytes')
  int get totalBytes;

  /// Space available to the server.
  @BuiltValueField(wireName: r'free_bytes')
  int get freeBytes;

  SpaceCapacity._();

  factory SpaceCapacity([void updates(SpaceCapacityBuilder b)]) = _$SpaceCapacity;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(SpaceCapacityBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<SpaceCapacity> get serializer => _$SpaceCapacitySerializer();
}

class _$SpaceCapacitySerializer implements PrimitiveSerializer<SpaceCapacity> {
  @override
  final Iterable<Type> types = const [SpaceCapacity, _$SpaceCapacity];

  @override
  final String wireName = r'SpaceCapacity';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    SpaceCapacity object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'total_bytes';
    yield serializers.serialize(
      object.totalBytes,
      specifiedType: const FullType(int),
    );
    yield r'free_bytes';
    yield serializers.serialize(
      object.freeBytes,
      specifiedType: const FullType(int),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    SpaceCapacity object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required SpaceCapacityBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'total_bytes':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.totalBytes = valueDes;
          break;
        case r'free_bytes':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.freeBytes = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  SpaceCapacity deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = SpaceCapacityBuilder();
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

