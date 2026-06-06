// Package grpcsrv adapts the gRPC transport to the booking use cases. It only
// translates between protobuf messages and domain types; all behaviour lives in
// the use-case layer.
package grpcsrv

import (
	"context"
	"time"

	bookingv1 "github.com/MrRICBJ/booking-service/gen/booking/v1"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

// Server implements bookingv1.BookingServiceServer.
type Server struct {
	bookingv1.UnimplementedBookingServiceServer
	svc *usecase.Service
}

func New(svc *usecase.Service) *Server {
	return &Server{svc: svc}
}

func (s *Server) CreateRoom(ctx context.Context, req *bookingv1.CreateRoomRequest) (*bookingv1.CreateRoomResponse, error) {
	room, err := s.svc.CreateRoom(ctx, req.GetName())
	if err != nil {
		return nil, toStatus(err)
	}
	return &bookingv1.CreateRoomResponse{Room: &bookingv1.Room{Id: room.ID, Name: room.Name}}, nil
}

func (s *Server) Hold(ctx context.Context, req *bookingv1.HoldRequest) (*bookingv1.HoldResponse, error) {
	interval, err := fromProtoInterval(req.GetInterval())
	if err != nil {
		return nil, err
	}
	res, err := s.svc.Hold(ctx, usecase.HoldCommand{
		IdempotencyKey: req.GetIdempotencyKey(),
		RoomID:         req.GetRoomId(),
		Interval:       interval,
		TTL:            time.Duration(req.GetTtlSeconds()) * time.Second,
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &bookingv1.HoldResponse{Booking: toProtoBooking(res.Booking)}, nil
}

func (s *Server) Confirm(ctx context.Context, req *bookingv1.ConfirmRequest) (*bookingv1.ConfirmResponse, error) {
	res, err := s.svc.Confirm(ctx, usecase.ConfirmCommand{
		IdempotencyKey: req.GetIdempotencyKey(),
		BookingID:      req.GetBookingId(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &bookingv1.ConfirmResponse{Booking: toProtoBooking(res.Booking)}, nil
}

func (s *Server) Cancel(ctx context.Context, req *bookingv1.CancelRequest) (*bookingv1.CancelResponse, error) {
	res, err := s.svc.Cancel(ctx, usecase.CancelCommand{
		IdempotencyKey: req.GetIdempotencyKey(),
		BookingID:      req.GetBookingId(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &bookingv1.CancelResponse{Booking: toProtoBooking(res.Booking)}, nil
}

func (s *Server) GetBooking(ctx context.Context, req *bookingv1.GetBookingRequest) (*bookingv1.GetBookingResponse, error) {
	b, err := s.svc.GetBooking(ctx, req.GetBookingId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &bookingv1.GetBookingResponse{Booking: toProtoBooking(b)}, nil
}
