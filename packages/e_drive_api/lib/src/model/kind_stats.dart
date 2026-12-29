//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/kind_total.dart';
import 'package:e_drive_api/src/model/skipped_space.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'kind_stats.g.dart';

/// KindStats
///
/// Properties:
/// * [kinds] - One entry per kind, always all six, in the order of `FileKind`.
/// * [skippedSpaces] - Spaces that were not queried, so their files are missing from `kinds`.
@BuiltValue()
abstract class KindStats implements Built<KindStats, KindStatsBuilder> {
  /// One entry per kind, always all six, in the order of `FileKind`.
  @BuiltValueField(wireName: r'kinds')
  BuiltList<KindTotal> get kinds;

  /// Spaces that were not queried, so their files are missing from `kinds`.
  @BuiltValueField(wireName: r'skipped_spaces')
  BuiltList<SkippedSpace> get skippedSpaces;

  KindStats._();

  factory KindStats([void updates(KindStatsBuilder b)]) = _$KindStats;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(KindStatsBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<KindStats> get serializer => _$KindStatsSerializer();
}

class _$KindStatsSerializer implements PrimitiveSerializer<KindStats> {
  @override
  final Iterable<Type> types = const [KindStats, _$KindStats];

  @override
  final String wireName = r'KindStats';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    KindStats object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'kinds';
    yield serializers.serialize(
      object.kinds,
      specifiedType: const FullType(BuiltList, [FullType(KindTotal)]),
    );
    yield r'skipped_spaces';
    yield serializers.serialize(
      object.skippedSpaces,
      specifiedType: const FullType(BuiltList, [FullType(SkippedSpace)]),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    KindStats object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required KindStatsBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'kinds':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(KindTotal)]),
          ) as BuiltList<KindTotal>;
          result.kinds.replace(valueDes);
          break;
        case r'skipped_spaces':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(SkippedSpace)]),
          ) as BuiltList<SkippedSpace>;
          result.skippedSpaces.replace(valueDes);
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  KindStats deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = KindStatsBuilder();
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

