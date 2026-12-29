//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'skipped_space.g.dart';

/// SkippedSpace
///
/// Properties:
/// * [id] 
/// * [name] 
/// * [status] - Status of the space (`offline`, `suspended`), or `error` if its index could not be read.
@BuiltValue()
abstract class SkippedSpace implements Built<SkippedSpace, SkippedSpaceBuilder> {
  @BuiltValueField(wireName: r'id')
  String get id;

  @BuiltValueField(wireName: r'name')
  String get name;

  /// Status of the space (`offline`, `suspended`), or `error` if its index could not be read.
  @BuiltValueField(wireName: r'status')
  String get status;

  SkippedSpace._();

  factory SkippedSpace([void updates(SkippedSpaceBuilder b)]) = _$SkippedSpace;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(SkippedSpaceBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<SkippedSpace> get serializer => _$SkippedSpaceSerializer();
}

class _$SkippedSpaceSerializer implements PrimitiveSerializer<SkippedSpace> {
  @override
  final Iterable<Type> types = const [SkippedSpace, _$SkippedSpace];

  @override
  final String wireName = r'SkippedSpace';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    SkippedSpace object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'id';
    yield serializers.serialize(
      object.id,
      specifiedType: const FullType(String),
    );
    yield r'name';
    yield serializers.serialize(
      object.name,
      specifiedType: const FullType(String),
    );
    yield r'status';
    yield serializers.serialize(
      object.status,
      specifiedType: const FullType(String),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    SkippedSpace object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required SkippedSpaceBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.id = valueDes;
          break;
        case r'name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.name = valueDes;
          break;
        case r'status':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.status = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  SkippedSpace deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = SkippedSpaceBuilder();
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

