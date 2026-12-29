//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/file_kind.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'kind_total.g.dart';

/// KindTotal
///
/// Properties:
/// * [kind] 
/// * [count] 
/// * [bytes] 
@BuiltValue()
abstract class KindTotal implements Built<KindTotal, KindTotalBuilder> {
  @BuiltValueField(wireName: r'kind')
  FileKind get kind;
  // enum kindEnum {  images,  videos,  documents,  audio,  archives,  other,  };

  @BuiltValueField(wireName: r'count')
  int get count;

  @BuiltValueField(wireName: r'bytes')
  int get bytes;

  KindTotal._();

  factory KindTotal([void updates(KindTotalBuilder b)]) = _$KindTotal;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(KindTotalBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<KindTotal> get serializer => _$KindTotalSerializer();
}

class _$KindTotalSerializer implements PrimitiveSerializer<KindTotal> {
  @override
  final Iterable<Type> types = const [KindTotal, _$KindTotal];

  @override
  final String wireName = r'KindTotal';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    KindTotal object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'kind';
    yield serializers.serialize(
      object.kind,
      specifiedType: const FullType(FileKind),
    );
    yield r'count';
    yield serializers.serialize(
      object.count,
      specifiedType: const FullType(int),
    );
    yield r'bytes';
    yield serializers.serialize(
      object.bytes,
      specifiedType: const FullType(int),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    KindTotal object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required KindTotalBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'kind':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(FileKind),
          ) as FileKind;
          result.kind = valueDes;
          break;
        case r'count':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.count = valueDes;
          break;
        case r'bytes':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.bytes = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  KindTotal deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = KindTotalBuilder();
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

