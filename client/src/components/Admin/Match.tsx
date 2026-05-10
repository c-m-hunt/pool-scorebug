import { useEffect, useState } from "react";

import { Button, ButtonGroup, Col, Form, Row } from "react-bootstrap";
import { validateMatch } from "../../validation";
import { Match as IMatch, MatchType, PlayingColour } from "./../../types";
import { Errors } from "./partials/Errors";

interface MatchProps {
	match: IMatch;
	matchType: MatchType;
	saveMatch: (match: IMatch) => void;
}

export const Match = (props: MatchProps) => {
	const { match, matchType, saveMatch } = props;
	const [errors, setErrors] = useState([] as string[]);

	const [values, setValues] = useState<IMatch>({
		homeTeam: match.homeTeam,
		awayTeam: match.awayTeam,
		homeScore: match.homeScore,
		awayScore: match.awayScore,
		homeColour: match.homeColour,
	});

	const isSingle = matchType === "single";
	const homeLabel = isSingle ? "Player 1" : "Home team";
	const awayLabel = isSingle ? "Player 2" : "Away team";

	const getNewMatch = (
		event: React.ChangeEvent<HTMLInputElement>,
		valAsInt: boolean,
	): IMatch => {
		const { name, value } = event.target;
		const newMatch = {
			...values,
			[name]: valAsInt ? parseInt(value) : value,
		};
		setValues(newMatch);
		return newMatch;
	};

	const handleTeamChange = (event: React.ChangeEvent<HTMLInputElement>) => {
		getNewMatch(event, false);
	};

	const handleScoreChange = (event: React.ChangeEvent<HTMLInputElement>) => {
		getNewMatch(event, true);
	};

	const handleTeamBlur = (event: React.FocusEvent<HTMLInputElement>) => {
		const newMatch = getNewMatch(event, false);
		if (errors.length === 0) {
			saveMatch(newMatch);
		}
	};

	const handleScoreBlur = (event: React.FocusEvent<HTMLInputElement>) => {
		const newMatch = getNewMatch(event, true);
		if (errors.length === 0) {
			saveMatch(newMatch);
		}
	};

	const setHomeColour = (colour: PlayingColour | undefined = undefined) => {
		const newValues = { ...values, homeColour: colour };
		setValues(newValues);
		saveMatch(newValues);
	};

	useEffect(() => {
		const errors = validateMatch(values);
		setErrors(errors);
	}, [values]);

	useEffect(() => {
		setValues(match);
	}, [match]);

	return (
		<Form>
			<Row className="mb-3">
				<Col xs={4}>
					<Form.Group controlId="formHomeTeam">
						<Form.Control
							type="text"
							placeholder={homeLabel}
							name="homeTeam"
							value={values.homeTeam}
							onChange={handleTeamChange}
							onBlur={handleTeamBlur}
						/>
					</Form.Group>
				</Col>
				<Col xs={2}>
					<Form.Group controlId="formHomeScore">
						<Form.Control
							type="number"
							placeholder="Home score"
							name="homeScore"
							value={values.homeScore || 0}
							onChange={handleScoreChange}
							onBlur={handleScoreBlur}
						/>
					</Form.Group>
				</Col>
				<Col xs={2}>
					<Form.Group controlId="formAwayScore">
						<Form.Control
							type="number"
							placeholder="Away score"
							name="awayScore"
							value={values.awayScore || 0}
							onChange={handleScoreChange}
							onBlur={handleScoreBlur}
						/>
					</Form.Group>
				</Col>
				<Col xs={4}>
					<Form.Group controlId="formAwayTeam">
						<Form.Control
							type="text"
							placeholder={awayLabel}
							name="awayTeam"
							value={values.awayTeam}
							onChange={handleTeamChange}
							onBlur={handleTeamBlur}
						/>
					</Form.Group>
				</Col>
			</Row>
			{isSingle && (
				<Row className="mb-3">
					<Col xs={6}>
						{!values.homeColour && (
							<ButtonGroup aria-label="Select colour">
								<Button variant="warning" onClick={() => setHomeColour("yellow")}>
									{values.homeTeam || "Player 1"} on yellow
								</Button>{" "}
								<Button variant="danger" onClick={() => setHomeColour("red")}>
									{values.homeTeam || "Player 1"} on red
								</Button>
							</ButtonGroup>
						)}
						{values.homeColour && (
							<Button variant="primary" onClick={() => setHomeColour(undefined)}>
								Remove colour ({values.homeColour})
							</Button>
						)}
					</Col>
				</Row>
			)}
			{errors.length > 0 && (
				<Row className="mb-3">
					<Col>
						<Errors errors={errors} />
					</Col>
				</Row>
			)}
		</Form>
	);
};
