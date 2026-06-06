package grpcsrv

import (
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	bookingv1 "github.com/MrRICBJ/booking-service/gen/booking/v1"
	"github.com/MrRICBJ/booking-service/internal/domain"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

func toProtoStatus(s domain.Status) bookingv1.BookingStatus {
	switch s {
	case domain.StatusHeld:
		return bookingv1.BookingStatus_BOOKING_STATUS_HELD
	case domain.StatusConfirmed:
		return bookingv1.BookingStatus_BOOKING_STATUS_CONFIRMED
	case domain.StatusCancelled:
		return bookingv1.BookingStatus_BOOKING_STATUS_CANCELLED
	case domain.StatusExpired:
		return bookingv1.BookingStatus_BOOKING_STATUS_EXPIRED
	default:
		return bookingv1.BookingStatus_BOOKING_STATUS_UNSPECIFIED
	}
}

func toProtoBooking(b *domain.Booking) *bookingv1.Booking {
	pb := &bookingv1.Booking{
		Id:     b.ID,
		RoomId: b.RoomID,
		Interval: &bookingv1.Interval{
			Start: b.Interval.Start.UTC().Format(time.RFC3339),
			End:   b.Interval.End.UTC().Format(time.RFC3339),
		},
		Status:  toProtoStatus(b.Status),
		Version: b.Version,
	}
	if b.Status == domain.StatusHeld {
		pb.HoldExpiresAt = b.HoldExpiresAt.UTC().Format(time.RFC3339)
	}
	return pb
}

func fromProtoInterval(in *bookingv1.Interval) (domain.Interval, error) {
	if in == nil {
		return domain.Interval{}, status.Error(codes.InvalidArgument, "interval is required")
	}
	start, err := time.Parse(time.RFC3339, in.GetStart())
	if err != nil {
		return domain.Interval{}, status.Error(codes.InvalidArgument, "invalid interval.start: "+err.Error())
	}
	end, err := time.Parse(time.RFC3339, in.GetEnd())
	if err != nil {
		return domain.Interval{}, status.Error(codes.InvalidArgument, "invalid interval.end: "+err.Error())
	}
	iv, err := domain.NewInterval(start, end)
	if err != nil {
		return domain.Interval{}, toStatus(err)
	}
	return iv, nil
}

// toStatus maps domain and use-case errors to gRPC status codes so clients get
// meaningful, stable codes instead of opaque Internal errors.
func toStatus(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrRoomNotFound), errors.Is(err, domain.ErrBookingNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrSlotUnavailable),
		errors.Is(err, domain.ErrInvalidTransition),
		errors.Is(err, domain.ErrHoldExpired):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domain.ErrInvalidInterval),
		errors.Is(err, domain.ErrInvalidTTL),
		errors.Is(err, domain.ErrEmptyRoomName),
		errors.Is(err, usecase.ErrMissingIdempotencyKey),
		errors.Is(err, usecase.ErrEmptyRoomID),
		errors.Is(err, usecase.ErrEmptyBookingID):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
