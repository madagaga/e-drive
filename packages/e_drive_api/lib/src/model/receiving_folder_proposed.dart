//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'receiving_folder_proposed.g.dart';

/// ReceivingFolderProposed
///
/// Properties:
/// * [spaceId] 
/// * [spaceName] 
/// * [freeBytes] 
@BuiltValue()
abstract class ReceivingFolderProposed implements Built<ReceivingFolderProposed, ReceivingFolderProposedBuilder> {
  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  @BuiltValueField(wireName: r'space_name')
  String get spaceName;

  @BuiltValueField(wireName: r'free_bytes')
  int get freeBytes;

  ReceivingFolderProposed._();

  factory ReceivingFolderProposed([void updates(ReceivingFolderProposedBuilder b)]) = _$ReceivingFolderProposed;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(ReceivingFolderProposedBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<ReceivingFolderProposed> get serializer => _$ReceivingFolderProposedSerializer();
}

class _$ReceivingFolderProposedSerializer implements PrimitiveSerializer<ReceivingFolderProposed> {
  @override
  final Iterable<Type> types = const [ReceivingFolderProposed, _$ReceivingFolderProposed];

  @override
  final String wireName = r'ReceivingFolderProposed';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    ReceivingFolderProposed object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'space_id';
    yield serializers.serialize(
      object.spaceId,
      specifiedType: const FullType(String),
    );
    yield r'space_name';
    yield serializers.serialize(
      object.spaceName,
      specifiedType: const FullType(String),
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
    ReceivingFolderProposed object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required ReceivingFolderProposedBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'space_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceId = valueDes;
          break;
        case r'space_name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceName = valueDes;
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
  ReceivingFolderProposed deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = ReceivingFolderProposedBuilder();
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

