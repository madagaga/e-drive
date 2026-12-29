//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'photos_summary_months_inner.g.dart';

/// PhotosSummaryMonthsInner
///
/// Properties:
/// * [year] 
/// * [month] 
/// * [count] 
@BuiltValue()
abstract class PhotosSummaryMonthsInner implements Built<PhotosSummaryMonthsInner, PhotosSummaryMonthsInnerBuilder> {
  @BuiltValueField(wireName: r'year')
  int get year;

  @BuiltValueField(wireName: r'month')
  int get month;

  @BuiltValueField(wireName: r'count')
  int get count;

  PhotosSummaryMonthsInner._();

  factory PhotosSummaryMonthsInner([void updates(PhotosSummaryMonthsInnerBuilder b)]) = _$PhotosSummaryMonthsInner;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(PhotosSummaryMonthsInnerBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<PhotosSummaryMonthsInner> get serializer => _$PhotosSummaryMonthsInnerSerializer();
}

class _$PhotosSummaryMonthsInnerSerializer implements PrimitiveSerializer<PhotosSummaryMonthsInner> {
  @override
  final Iterable<Type> types = const [PhotosSummaryMonthsInner, _$PhotosSummaryMonthsInner];

  @override
  final String wireName = r'PhotosSummaryMonthsInner';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    PhotosSummaryMonthsInner object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'year';
    yield serializers.serialize(
      object.year,
      specifiedType: const FullType(int),
    );
    yield r'month';
    yield serializers.serialize(
      object.month,
      specifiedType: const FullType(int),
    );
    yield r'count';
    yield serializers.serialize(
      object.count,
      specifiedType: const FullType(int),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    PhotosSummaryMonthsInner object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required PhotosSummaryMonthsInnerBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'year':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.year = valueDes;
          break;
        case r'month':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.month = valueDes;
          break;
        case r'count':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.count = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  PhotosSummaryMonthsInner deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = PhotosSummaryMonthsInnerBuilder();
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

