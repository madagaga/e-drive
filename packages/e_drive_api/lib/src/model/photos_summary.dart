//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:e_drive_api/src/model/skipped_space.dart';
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/photos_summary_months_inner.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'photos_summary.g.dart';

/// PhotosSummary
///
/// Properties:
/// * [months] - Entries per calendar month (UTC), newest first; months without entry are absent.
/// * [total] - Number of entries of the timeline (the sum of the monthly counts).
/// * [indexing] - Visible media whose metadata is not extracted yet (they are not in the timeline).
/// * [thumbnailsPending] - Media of the timeline whose thumbnail is still to be generated.
/// * [pending] - `indexing` + `thumbnails_pending`.
/// * [skippedSpaces] 
@BuiltValue()
abstract class PhotosSummary implements Built<PhotosSummary, PhotosSummaryBuilder> {
  /// Entries per calendar month (UTC), newest first; months without entry are absent.
  @BuiltValueField(wireName: r'months')
  BuiltList<PhotosSummaryMonthsInner> get months;

  /// Number of entries of the timeline (the sum of the monthly counts).
  @BuiltValueField(wireName: r'total')
  int get total;

  /// Visible media whose metadata is not extracted yet (they are not in the timeline).
  @BuiltValueField(wireName: r'indexing')
  int get indexing;

  /// Media of the timeline whose thumbnail is still to be generated.
  @BuiltValueField(wireName: r'thumbnails_pending')
  int get thumbnailsPending;

  /// `indexing` + `thumbnails_pending`.
  @BuiltValueField(wireName: r'pending')
  int get pending;

  @BuiltValueField(wireName: r'skipped_spaces')
  BuiltList<SkippedSpace> get skippedSpaces;

  PhotosSummary._();

  factory PhotosSummary([void updates(PhotosSummaryBuilder b)]) = _$PhotosSummary;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(PhotosSummaryBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<PhotosSummary> get serializer => _$PhotosSummarySerializer();
}

class _$PhotosSummarySerializer implements PrimitiveSerializer<PhotosSummary> {
  @override
  final Iterable<Type> types = const [PhotosSummary, _$PhotosSummary];

  @override
  final String wireName = r'PhotosSummary';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    PhotosSummary object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'months';
    yield serializers.serialize(
      object.months,
      specifiedType: const FullType(BuiltList, [FullType(PhotosSummaryMonthsInner)]),
    );
    yield r'total';
    yield serializers.serialize(
      object.total,
      specifiedType: const FullType(int),
    );
    yield r'indexing';
    yield serializers.serialize(
      object.indexing,
      specifiedType: const FullType(int),
    );
    yield r'thumbnails_pending';
    yield serializers.serialize(
      object.thumbnailsPending,
      specifiedType: const FullType(int),
    );
    yield r'pending';
    yield serializers.serialize(
      object.pending,
      specifiedType: const FullType(int),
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
    PhotosSummary object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required PhotosSummaryBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'months':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(PhotosSummaryMonthsInner)]),
          ) as BuiltList<PhotosSummaryMonthsInner>;
          result.months.replace(valueDes);
          break;
        case r'total':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.total = valueDes;
          break;
        case r'indexing':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.indexing = valueDes;
          break;
        case r'thumbnails_pending':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.thumbnailsPending = valueDes;
          break;
        case r'pending':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.pending = valueDes;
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
  PhotosSummary deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = PhotosSummaryBuilder();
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

